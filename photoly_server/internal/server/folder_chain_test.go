package server

import (
	"path/filepath"
	"testing"

	"github.com/WiscWebGroup/photoly/photoly_server/internal/storage"
)

func TestFolderChain(t *testing.T) {
	f := newLibraryTest(t)
	a := f.folder(f.root, "a")
	b := f.folder(a, "b")
	c := f.folder(b, "c")
	root := filepath.Dir(f.dir)
	dir, source, err := storage.Folder(f.ctx, f.a.Pool, root, c)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(f.dir, "a", "b", "c"); dir != want || source.Kind != "local" {
		t.Fatalf("got %q (%s), want %q", dir, source.Kind, want)
	}
	if dir, _, err = storage.Folder(f.ctx, f.a.Pool, root, f.root); err != nil || dir != f.dir {
		t.Fatalf("root: %q %v", dir, err)
	}
	if _, _, err = storage.Folder(f.ctx, f.a.Pool, root, 2_000_000_000); err == nil {
		t.Fatal("missing folder must fail")
	}
	// A corrupted parent chain is refused rather than walked forever.
	if _, err = f.a.Pool.Exec(f.ctx, `ALTER TABLE namespace DISABLE TRIGGER USER`); err != nil {
		t.Skip("cannot disable namespace triggers:", err)
	}
	_, err = f.a.Pool.Exec(f.ctx, `UPDATE namespace SET ns_parent_id=$2 WHERE ns_id=$1`, a, c)
	_, _ = f.a.Pool.Exec(f.ctx, `ALTER TABLE namespace ENABLE TRIGGER USER`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.a.Pool.Exec(f.ctx, `UPDATE namespace SET ns_parent_id=$2 WHERE ns_id=$1`, a, f.root) })
	if _, _, err = storage.Folder(f.ctx, f.a.Pool, root, c); err == nil || err.Error() != "folder_cycle" {
		t.Fatalf("cycle: %v", err)
	}
}
