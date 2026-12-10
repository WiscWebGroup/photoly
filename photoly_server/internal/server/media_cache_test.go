package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

const (
	immutableCache = "private, max-age=31536000, immutable"
	revalidateOnly = "private, no-cache"
)

func (f *libraryTest) get(path string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	return w
}

func TestMediaCacheHeaders(t *testing.T) {
	f := newLibraryTest(t)
	id := f.upload(f.root, "a.png")

	list := f.ok("GET", fmt.Sprintf("/photo/getByNamespace?nsId=%d", f.root), nil).([]any)
	if len(list) != 1 || list[0].(map[string]any)["contentVersion"] != float64(1) {
		t.Fatalf("photo list must carry contentVersion: %v", list)
	}

	thumb := fmt.Sprintf("/photo/renderThumbnail/%s?photoId=%d", f.token, id)
	render := fmt.Sprintf("/photo/render/%s?photoId=%d", f.token, id)
	for _, c := range []struct{ url, want string }{
		{thumb + "&contentVersion=1", immutableCache},
		{render + "&contentVersion=1", immutableCache},
		{thumb, revalidateOnly},
		{thumb + "&contentVersion=0", revalidateOnly},
		{thumb + "&contentVersion=2", revalidateOnly},
		{fmt.Sprintf("/photo/download/%s?photoId=%d", f.token, id), "private, no-store"},
	} {
		w := f.get(c.url)
		if w.Code != 200 || w.Header().Get("Cache-Control") != c.want {
			t.Fatalf("%s: %d %q, want %q", c.url, w.Code, w.Header().Get("Cache-Control"), c.want)
		}
	}

	// An unchanged file revalidates to 304 without a body.
	etag := f.get(thumb).Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	if w := f.get(thumb, "If-None-Match", etag); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("revalidation: %d %d bytes", w.Code, w.Body.Len())
	}

	// Errors are not given a caching policy, and other accounts still cannot read the photo.
	if w := f.get(fmt.Sprintf("/photo/renderThumbnail/%s?photoId=%d&contentVersion=1", f.token, id+1_000_000)); w.Code == 200 || w.Header().Get("Cache-Control") != "" {
		t.Fatalf("missing photo: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
	if w := f.get(fmt.Sprintf("/photo/renderThumbnail/not-a-session?photoId=%d&contentVersion=1", id)); w.Code != http.StatusForbidden {
		t.Fatalf("bad token: %d", w.Code)
	}

	// A thumbnail request that falls back to the original must not be cached as the thumbnail.
	thumbs, _ := filepath.Glob(filepath.Join(filepath.Dir(f.dir), ".assets", f.uuid, "*", "thumbnail.*"))
	if len(thumbs) != 1 {
		t.Fatalf("thumbnail files: %v", thumbs)
	}
	if err := os.Remove(thumbs[0]); err != nil {
		t.Fatal(err)
	}
	if w := f.get(thumb + "&contentVersion=1"); w.Code != 200 || w.Header().Get("Cache-Control") != revalidateOnly {
		t.Fatalf("fallback: %d %q", w.Code, w.Header().Get("Cache-Control"))
	}
}
