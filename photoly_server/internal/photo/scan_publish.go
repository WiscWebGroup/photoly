package photo

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/WiscWebGroup/photoly/photoly_server/internal/storage"
	"github.com/jackc/pgx/v5"
)

type scanKnown struct {
	identity, hash, version string
	size, mtime             int64
	identifier              *string
}

// Publication is deliberately narrower than reconciliation. Moves, path reuse,
// and ambiguous content matches need the complete scan and are finalized later.
func (snap *sourceSnapshot) canPublish(path string) bool {
	ent := snap.entries[path]
	if snap.prepared[path] == nil || snap.failures[path] != "" {
		return false
	}
	if VideoFormats[suffixOf(path)] && snap.pairIdentifiers[path] != "" {
		return false
	}
	for _, a := range snap.attachments {
		if a.path == path || a.identity != "" && a.identity == ent.identity {
			return false
		}
	}
	if old, exists := snap.knownPaths[path]; exists {
		return old.identity == ent.identity && (ent.identity == "" || snap.identityCounts[ent.identity] == 1)
	}
	if snap.knownIdentities[ent.identity] && ent.identity != "" || snap.missingHashes[ent.sha] {
		return false
	}
	return ent.identity == "" || snap.identityCounts[ent.identity] == 1
}

// checkPublishPath revalidates the file and every ancestor, without another walk.
func (snap *sourceSnapshot) checkPublishPath(ctx context.Context, path string) error {
	if !snap.unchanged(ctx, path, snap.entries[path]) {
		return errors.New("stale_scan_retry")
	}
	for p := filepath.Dir(path); ; p = filepath.Dir(p) {
		ent, ok := snap.entries[p]
		if !ok || !ent.dir {
			return errors.New("stale_scan_retry")
		}
		if snap.tree != nil {
			key := p
			if key == "." {
				key = ""
			}
			v, err := snap.tree.Property(ctx, key)
			if err != nil {
				return err
			}
			if !v.Directory || v.Identity != ent.identity {
				return errors.New("storage_root_identity_changed")
			}
		} else {
			resolved, err := storage.NoLinks(filepath.Join(snap.root, p))
			if err != nil {
				return err
			}
			st, err := os.Lstat(resolved)
			if err != nil || !st.IsDir() || storage.Identity(st) != ent.identity {
				return errors.New("storage_root_identity_changed")
			}
		}
		if p == "." {
			break
		}
	}
	return nil
}

var errScanDirectoryDeferred = errors.New("scan directory requires final reconciliation")

func (s *Service) publishScanBatch(ctx context.Context, snap *sourceSnapshot, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	// Potentially slow remote checks happen before taking database locks.
	for _, p := range paths {
		if err := snap.checkPublishPath(ctx, p); err != nil {
			return err
		}
	}
	ctx = context.WithValue(storage.ExclusiveUser(ctx), scanBatchUsageKey{}, true)
	var revision int64
	committed := []string{}
	err := s.atomic(ctx, snap.source.UserID, true, func(tx pgx.Tx, u UserRow, f *Files) error {
		if err := storage.LockSource(ctx, tx, snap.source); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM storage_source WHERE id=$1 FOR UPDATE`, snap.source.ID); err != nil {
			return err
		}
		current, err := storage.GetSource(ctx, tx, snap.source.ID)
		if err != nil {
			return err
		}
		if current.ConfigVersion != snap.source.ConfigVersion || current.Revision != snap.source.Revision {
			return errors.New("stale_scan_retry")
		}
		// Recheck the configured local root, including allowlist changes.
		if _, _, err = storage.Folder(ctx, tx, s.Root, snap.rootID); err != nil {
			return err
		}
		dirs := map[string]int64{".": snap.rootID}
		var directory func(string) (int64, error)
		directory = func(path string) (int64, error) {
			if id, ok := dirs[path]; ok {
				return id, nil
			}
			parent, err := directory(filepath.Dir(path))
			if err != nil {
				return 0, err
			}
			ent := snap.entries[path]
			var id int64
			var identity string
			var mount bool
			err = tx.QueryRow(ctx, `SELECT ns_id,fs_identity,is_mount FROM namespace WHERE source_id=$1 AND ns_parent_id=$2 AND ns_name=$3`, snap.source.ID, parent, filepath.Base(path)).Scan(&id, &identity, &mount)
			if err == nil {
				if identity != ent.identity || mount {
					return 0, errScanDirectoryDeferred
				}
			} else if err == pgx.ErrNoRows {
				var occupied bool
				if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM namespace WHERE source_id=$1 AND fs_identity=$2 AND fs_identity<>'') OR EXISTS(SELECT 1 FROM namespace WHERE ns_parent_id=$3 AND ns_name=$4)`, snap.source.ID, ent.identity, parent, filepath.Base(path)).Scan(&occupied); err != nil {
					return 0, err
				}
				if occupied {
					return 0, errScanDirectoryDeferred
				}
				err = tx.QueryRow(ctx, `INSERT INTO namespace(ns_name,ns_parent_id,user_id,fs_identity) VALUES($1,$2,$3,$4) RETURNING ns_id`, filepath.Base(path), parent, u.ID, ent.identity).Scan(&id)
				if err != nil {
					return 0, err
				}
			} else {
				return 0, err
			}
			dirs[path] = id
			return id, nil
		}
		for _, path := range paths {
			ns, err := directory(filepath.Dir(path))
			if errors.Is(err, errScanDirectoryDeferred) {
				continue
			}
			if err != nil {
				return err
			}
			ent := snap.entries[path]
			var pid int64
			var uuid, oldHash string
			err = tx.QueryRow(ctx, `SELECT photo_id,photo_uuid,coalesce(content_sha256,'') FROM photo WHERE source_id=$1 AND ns_id=$2 AND file_name=$3`, snap.source.ID, ns, filepath.Base(path)).Scan(&pid, &uuid, &oldHash)
			if err == pgx.ErrNoRows {
				uuid = NewUUID()
				name := filepath.Base(path)
				format := strings.TrimPrefix(filepath.Ext(name), ".")
				err = tx.QueryRow(ctx, `INSERT INTO photo(photo_name,upload_date,format,ns_id,visibility,token,photo_uuid,user_id,file_name,content_sha256) VALUES($1,$2,$3,$4,0,$5,$6,$7,$8,$9) RETURNING photo_id`, strings.TrimSuffix(name, filepath.Ext(name)), s.Now(), format, ns, NewUUID(), uuid, u.ID, name, ent.sha).Scan(&pid)
				if err != nil {
					return err
				}
				if err = storage.CreateAssets(ctx, tx, s.Root, pid, uuid, name, format, ns); err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `UPDATE photo SET fs_identity=$2,fs_size=$3,fs_mtime=$4,remote_version=$5,missing_scans=0,content_sha256=$6::text,content_version=content_version+CASE WHEN content_sha256 IS DISTINCT FROM $6::text THEN 1 ELSE 0 END WHERE photo_id=$1`, pid, ent.identity, ent.size, ent.mtime, ent.version, ent.sha); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `UPDATE media_asset SET version=$2,namespace_id=$3 WHERE photo_id=$1 AND role='original'`, pid, ent.version, ns); err != nil {
				return err
			}
			if oldHash != ent.sha {
				if err = s.indexDerivatives(ctx, tx, f, u, pid, uuid, snap.originals[path], snap.prepared[path]); err != nil {
					return err
				}
			}
			if err = snap.checkPublishPath(ctx, path); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `DELETE FROM storage_scan_failure WHERE source_id=$1 AND path=$2`, snap.source.ID, path); err != nil {
				return err
			}
			committed = append(committed, path)
		}
		// Capture only our own revision before releasing locks. Never adopt a later
		// reader's revision, which might hide a concurrent edit from the next batch.
		return tx.QueryRow(ctx, `SELECT revision FROM storage_source WHERE id=$1`, snap.source.ID).Scan(&revision)
	})
	if err != nil {
		return err
	}
	snap.source.Revision = revision
	for _, p := range committed {
		snap.published[p] = true
		prep := snap.prepared[p]
		if prep.Thumbnail != "" {
			_ = os.Remove(prep.Thumbnail)
			defer os.Remove(filepath.Dir(prep.Thumbnail))
		}
		if prep.Preview != "" {
			_ = os.Remove(prep.Preview)
			defer os.Remove(filepath.Dir(prep.Preview))
		}
		delete(snap.prepared, p)
	}
	return nil
}

// Legacy rows have no persisted pairing metadata. Inspect only when this scan
// has a possible Live Photo movie; never regenerate their existing derivatives.
func (s *Service) loadLegacyPairIdentifiers(ctx context.Context, snap *sourceSnapshot) error {
	needed := false
	for p, id := range snap.pairIdentifiers {
		if id != "" && VideoFormats[suffixOf(p)] {
			needed = true
			break
		}
	}
	if !needed {
		return nil
	}
	for p, old := range snap.knownPaths {
		ent, exists := snap.entries[p]
		if !exists || !snap.contains(p) || !ImageFormats[suffixOf(p)] || old.identifier != nil {
			continue
		}
		if _, read := snap.pairIdentifiers[p]; read {
			continue
		}
		if old.identity != ent.identity || old.size != ent.size || old.mtime != ent.mtime || old.version != ent.version {
			continue
		}

		f, err := os.CreateTemp(snap.work, "pair-metadata-*")
		if err != nil {
			return err
		}
		filename := f.Name()
		if snap.tree != nil {
			err = snap.tree.CopyTo(ctx, p, f, ent.tree())
		} else {
			var in *os.File
			in, err = storage.OpenFile(filepath.Join(snap.root, p))
			if err == nil {
				_, err = io.Copy(f, in)
				in.Close()
			}
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(filename)
			return err
		}
		meta := s.ReadMetadata(ctx, filename)
		_ = os.Remove(filename)

		if !snap.unchanged(ctx, p, ent) {
			return errors.New("stale_scan_retry")
		}
		id, _ := meta["ContentIdentifier"].(string)
		snap.pairIdentifiers[p] = id
	}
	return nil
}
