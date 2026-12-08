package photo

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/WiscWebGroup/photoly/photoly_server/internal/storage"
)

const scanPublishSize = 32
const scanPublishInterval = 2 * time.Second

type scanPreparedResult struct {
	path, original, work string
	entry                diskEntry
	prepared             *Prepared
	err                  error
}

func (s *Service) prepareScanFile(ctx context.Context, snap *sourceSnapshot, p string, ent diskEntry, number int) (r scanPreparedResult) {
	r.path, r.entry = p, ent
	r.work = filepath.Join(snap.work, fmt.Sprintf("prepared-%d", number))
	r.original = filepath.Join(r.work, "original"+filepath.Ext(p))
	if r.err = os.Mkdir(r.work, 0700); r.err != nil {
		return
	}
	out, err := os.Create(r.original)
	if err != nil {
		r.err = err
		return
	}
	if snap.tree != nil {
		err = snap.tree.CopyTo(ctx, p, out, ent.tree())
	} else {
		var in *os.File
		in, err = storage.OpenFile(filepath.Join(snap.root, p))
		if err == nil {
			_, err = io.Copy(out, in)
			in.Close()
		}
	}
	closeErr := out.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		r.err = err
		return
	}
	if !snap.unchanged(ctx, p, ent) {
		r.err = fmt.Errorf("file_changed_during_scan")
		return
	}
	r.entry.sha, r.err = hashFile(r.original)
	if r.err != nil {
		return
	}
	if r.entry.sha != snap.knownPaths[p].hash {
		r.prepared, r.err = s.Prepare(ctx, r.original, r.work)
		if r.err != nil {
			return
		}
	}
	if !snap.unchanged(ctx, p, ent) {
		r.err = fmt.Errorf("file_changed_during_processing")
	}
	return
}

// One producer preserves the existing per-source processing concurrency. A
// coordinator owns snapshot mutations and can flush while the next file is slow.
func (s *Service) processScanFiles(ctx context.Context, snap *sourceSnapshot, tasks map[string]diskEntry) (int, error) {
	ctx, cancel := context.WithCancel(ctx)
	results := make(chan scanPreparedResult, 1)
	done := make(chan struct{})
	paths := make([]string, 0, len(tasks))
	for p := range tasks {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	go func() {
		defer close(done)
		defer close(results)
		for i, p := range paths {
			if ctx.Err() != nil {
				return
			}
			r := s.prepareScanFile(ctx, snap, p, tasks[p], i)
			select {
			case results <- r:
			case <-ctx.Done():
				return
			}
		}
	}()
	defer func() { cancel(); <-done }()
	timer := time.NewTicker(scanPublishInterval)
	defer timer.Stop()
	pending := []string{}
	completed := 0
	flush := func() error {
		if err := s.publishScanBatch(ctx, snap, pending); err != nil {
			return err
		}
		pending = nil
		timer.Reset(scanPublishInterval)
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return completed, ctx.Err()
		case <-timer.C:
			if err := flush(); err != nil {
				return completed, err
			}
		case r, ok := <-results:
			if !ok {
				return completed, flush()
			}
			completed++
			if r.err != nil {
				snap.failures[r.path] = r.err.Error()
				_ = os.RemoveAll(r.work)
			} else {
				snap.entries[r.path] = r.entry
				if r.prepared != nil {
					snap.prepared[r.path] = r.prepared
					identifier, _ := r.prepared.Meta["ContentIdentifier"].(string)
					snap.pairIdentifiers[r.path] = identifier
				}
				keep := VideoFormats[suffixOf(r.path)] && snap.pairIdentifiers[r.path] != ""
				for _, a := range snap.attachments {
					if a.path == r.path || a.identity != "" && a.identity == r.entry.identity {
						keep = true
					}
				}
				if keep {
					snap.originals[r.path] = r.original
				} else {
					_ = os.Remove(r.original)
				}
				if snap.canPublish(r.path) {
					pending = append(pending, r.path)
				}
				if len(pending) >= scanPublishSize || len(pending) > 0 && len(snap.published) == 0 {
					if err := flush(); err != nil {
						return completed, err
					}
				}
			}
			if _, err := s.Pool.Exec(ctx, `UPDATE storage_source SET scan_completed=$2,scan_retries=$3 WHERE id=$1`, snap.source.ID, completed, len(snap.failures)); err != nil {
				return completed, err
			}
		}
	}
}
