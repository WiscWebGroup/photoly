package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WiscWebGroup/photoly/photoly_server/internal/photo"
	"github.com/WiscWebGroup/photoly/photoly_server/internal/testutil/davserver"
)

// Block a later GET rather than sleeping in the scanner: already prepared files
// must become readable while this remote transfer is still outstanding.
func progressiveDAV(t *testing.T, f *libraryTest, slow string) (string, int64, *atomic.Bool, <-chan struct{}, func()) {
	t.Helper()
	dir := t.TempDir()
	h := davserver.Handler(dir)
	block := &atomic.Bool{}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if block.Load() && r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/"+slow) {
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("STORAGE_WEBDAV_ALLOWED_HOSTS", srv.URL)
	t.Setenv("STORAGE_SECRET_KEY", "progressive-test-secret")
	data := f.ok("POST", "/user/storage/webdav", map[string]any{"name": "Progressive", "url": srv.URL + "/", "enabled": true}).(map[string]any)
	return dir, int64(data["sourceId"].(float64)), block, started, func() { close(release) }
}

func waitProgress(t *testing.T, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("incremental scan result was not published before the slow file completed")
}

func TestProgressiveScanVisibleBeforeCompletionAndResume(t *testing.T) {
	f := newLibraryTest(t)
	dir, sid, block, started, release := progressiveDAV(t, f, "zz-slow.png")
	defer release()
	scan := photo.For(f.a)
	// A missing record already observed once must not be deleted by intermediate batches.
	gone := filepath.Join(dir, "gone.png")
	if err := os.WriteFile(gone, append(pngData(), 0), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := scan.ScanSource(f.ctx, sid); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"aa-first.png", "ab-second.png", "zz-slow.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), pngData(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := scan.ScanSource(f.ctx, sid); err != nil {
		t.Fatal(err)
	} // observations only
	block.Store(true)
	ctx, cancel := context.WithCancel(f.ctx)
	finished := make(chan error, 1)
	go func() { finished <- scan.ScanSource(ctx, sid) }()
	defer cancel()
	select {
	case <-started:
	case <-time.After(15 * time.Second):
		t.Fatal("slow GET not reached")
	}
	waitProgress(t, func() bool {
		var n int
		err := f.a.Pool.QueryRow(f.ctx, `SELECT count(*) FROM photo WHERE source_id=$1 AND file_name IN ('aa-first.png','ab-second.png')`, sid).Scan(&n)
		return err == nil && n == 2
	})
	var pid, ns int64
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT photo_id,ns_id FROM photo WHERE source_id=$1 AND file_name='aa-first.png'`, sid).Scan(&pid, &ns); err != nil {
		t.Fatal(err)
	}
	list := f.ok("GET", fmt.Sprintf("/photo/getByNamespace?nsId=%d", ns), nil).([]any)
	if len(list) < 2 {
		t.Fatalf("published photos absent from list: %v", list)
	}
	for _, route := range []string{"renderThumbnail", "render"} {
		w := f.request("GET", fmt.Sprintf("/photo/%s/%s?photoId=%d", route, f.token, pid), "", nil)
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "image/") || w.Body.Len() == 0 {
			t.Fatalf("%s unavailable: %d %s", route, w.Code, w.Body.String())
		}
	}
	var status string
	var missing int
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT scan_status FROM storage_source WHERE id=$1`, sid).Scan(&status); err != nil || status != "scanning" {
		t.Fatalf("premature completion: %s %v", status, err)
	}
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT missing_scans FROM photo WHERE source_id=$1 AND file_name='gone.png'`, sid).Scan(&missing); err != nil || missing != 1 {
		t.Fatalf("partial scan confirmed deletion: %d %v", missing, err)
	}
	var used int64
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT used_bytes FROM "user" WHERE user_id=$1`, f.uid).Scan(&used); err != nil || used != scan.Usage(f.uuid) {
		t.Fatalf("batch quota mismatch: %d actual %d %v", used, scan.Usage(f.uuid), err)
	}
	cancel()
	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("expected cancelled scan")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("scan cancellation blocked")
	}
	block.Store(false)
	if err := scan.ScanSource(f.ctx, sid); err != nil {
		t.Fatal(err)
	}
	var resumed int64
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT photo_id FROM photo WHERE source_id=$1 AND file_name='aa-first.png'`, sid).Scan(&resumed); err != nil || resumed != pid {
		t.Fatalf("resume changed ID: %d -> %d %v", pid, resumed, err)
	}
	var n int
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT count(*) FROM photo WHERE source_id=$1`, sid).Scan(&n); err != nil || n != 3 {
		t.Fatalf("final count %d %v", n, err)
	}
}

func TestProgressiveLivePhotoResumesPairing(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg required")
	}
	f := newLibraryTest(t)
	dir, sid, block, started, release := progressiveDAV(t, f, "zz-live.mov")
	defer release()
	if err := os.WriteFile(filepath.Join(dir, "aa-cover.jpg"), liveJPEG(t, "resume-live-pair"), 0600); err != nil {
		t.Fatal(err)
	}
	movie := filepath.Join(dir, "zz-live.mov")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=16x16:d=0.2", "-c:v", "libx264", "-threads", "1", "-metadata", "com.apple.quicktime.content.identifier=resume-live-pair", "-movflags", "use_metadata_tags", movie)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %s %v", out, err)
	}
	scan := photo.For(f.a)
	if err := scan.ScanSource(f.ctx, sid); err != nil {
		t.Fatal(err)
	}
	block.Store(true)
	ctx, cancel := context.WithCancel(f.ctx)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- scan.ScanSource(ctx, sid) }()
	select {
	case <-started:
	case <-time.After(15 * time.Second):
		t.Fatal("movie transfer not reached")
	}
	var pid int64
	waitProgress(t, func() bool {
		return f.a.Pool.QueryRow(f.ctx, `SELECT photo_id FROM photo WHERE source_id=$1 AND file_name='aa-cover.jpg'`, sid).Scan(&pid) == nil
	})
	var live bool
	var identifier string
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT live,content_identifier FROM photo_media WHERE photo_id=$1`, pid).Scan(&live, &identifier); err != nil || live || identifier != "resume-live-pair" {
		t.Fatalf("static-first metadata: %v %q %v", live, identifier, err)
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("cancel failed")
	}
	block.Store(false)
	if err := scan.ScanSource(f.ctx, sid); err != nil {
		t.Fatal(err)
	}
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT live FROM photo_media WHERE photo_id=$1`, pid).Scan(&live); err != nil || !live {
		t.Fatalf("resume lost pairing: %v %v", live, err)
	}
	var count int
	if err := f.a.Pool.QueryRow(f.ctx, `SELECT count(*) FROM photo WHERE source_id=$1`, sid).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate movie: %d %v", count, err)
	}
}

func TestProgressiveBatchRollback(t *testing.T) {
 f:=newLibraryTest(t)
 dir,sid,block,started,release:=progressiveDAV(t,f,"zz-slow.png")
 defer release()
 for _,name:=range []string{"aa-first.png","ab-second.png","ac-fail.png","zz-slow.png"}{
  if err:=os.WriteFile(filepath.Join(dir,name),pngData(),0600);err!=nil{t.Fatal(err)}
 }
 scan:=photo.For(f.a)
 if err:=scan.ScanSource(f.ctx,sid);err!=nil{t.Fatal(err)}
 trigger:=fmt.Sprintf("progressive_fail_%d",sid)
 sql:=fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.user_id=%d AND NEW.file_name='ac-fail.png' THEN RAISE EXCEPTION 'injected batch failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER %s BEFORE INSERT ON photo FOR EACH ROW EXECUTE FUNCTION %s()`,trigger,f.uid,trigger,trigger)
 if _,err:=f.a.Pool.Exec(f.ctx,sql);err!=nil{t.Fatal(err)}
 t.Cleanup(func(){_,_=f.a.Pool.Exec(context.Background(),fmt.Sprintf(`DROP TRIGGER %s ON photo; DROP FUNCTION %s()`,trigger,trigger))})
 block.Store(true)
 ctx,cancel:=context.WithCancel(f.ctx)
 defer cancel()
 finished:=make(chan error,1)
 go func(){finished<-scan.ScanSource(ctx,sid)}()
 select{case <-started:case err:=<-finished:t.Fatalf("failed before pending batch: %v",err);case <-time.After(15*time.Second):t.Fatal("slow GET not reached")}
 select{case err:=<-finished:if err==nil || !strings.Contains(err.Error(),"injected batch failure"){t.Fatalf("wrong batch error: %v",err)};case <-time.After(10*time.Second):t.Fatal("batch timer did not flush")}
 var count int
 if err:=f.a.Pool.QueryRow(f.ctx,`SELECT count(*) FROM photo WHERE source_id=$1`,sid).Scan(&count);err!=nil || count!=1{t.Fatalf("partial transaction leaked: %d %v",count,err)}
 var used int64
 if err:=f.a.Pool.QueryRow(f.ctx,`SELECT used_bytes FROM "user" WHERE user_id=$1`,f.uid).Scan(&used);err!=nil || used!=scan.Usage(f.uuid){t.Fatalf("rollback leaked derivatives: %d vs %d %v",used,scan.Usage(f.uuid),err)}
}

func TestProgressiveConcurrentEditStopsStaleScan(t *testing.T) {
 f:=newLibraryTest(t)
 dir,sid,block,started,release:=progressiveDAV(t,f,"zz-slow.png")
 defer release()
 for _,name:=range []string{"aa-first.png","ab-second.png","zz-slow.png"}{
  if err:=os.WriteFile(filepath.Join(dir,name),pngData(),0600);err!=nil{t.Fatal(err)}
 }
 scan:=photo.For(f.a)
 if err:=scan.ScanSource(f.ctx,sid);err!=nil{t.Fatal(err)}
 block.Store(true)
 ctx,cancel:=context.WithCancel(f.ctx)
 defer cancel()
 finished:=make(chan error,1)
 go func(){finished<-scan.ScanSource(ctx,sid)}()
 select{case <-started:case <-time.After(15*time.Second):t.Fatal("slow GET not reached")}
 var pid int64
 waitProgress(t,func()bool{return f.a.Pool.QueryRow(f.ctx,`SELECT photo_id FROM photo WHERE source_id=$1 AND file_name='aa-first.png'`,sid).Scan(&pid)==nil})
 // Simulate an application metadata edit between two publication transactions.
 if _,err:=f.a.Pool.Exec(f.ctx,`UPDATE photo SET visibility=1 WHERE photo_id=$1`,pid);err!=nil{t.Fatal(err)}
 select{case err:=<-finished:if err==nil || err.Error()!="stale_scan_retry"{t.Fatalf("stale edit not detected: %v",err)};case <-time.After(10*time.Second):t.Fatal("stale batch did not stop")}
 var count int
 var queued bool
 if err:=f.a.Pool.QueryRow(f.ctx,`SELECT count(*) FROM photo WHERE source_id=$1`,sid).Scan(&count);err!=nil || count!=1{t.Fatalf("stale batch published: %d %v",count,err)}
 if err:=f.a.Pool.QueryRow(f.ctx,`SELECT scan_requested FROM storage_source WHERE id=$1`,sid).Scan(&queued);err!=nil || !queued{t.Fatalf("rescan not requested: %v %v",queued,err)}
}
