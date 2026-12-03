package ai

// snapshot_photo (app/ai/snapshot.py): read one photo's bytes for embedding, pinned to a
// content version, without holding the owner's lock while decoding.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"

	"github.com/WiscWebGroup/photoly/photoly_server/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Stored photos have no upload size limit; decodeRGB's pixel guard bounds decoding, so
// this cap only stops a pathological file from being buffered whole.
// ponytail: whole-file buffer, stream into the decoder if memory matters.
const maxStoredImageBytes = 256 << 20

// readBounded caps client uploads at the advertised maxImageBytes.
func readBounded(r io.Reader) ([]byte, error) { return readLimit(r, maxImageBytes) }

func readLimit(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fail("image_too_large", 413)
	}
	if len(data) == 0 {
		return nil, fail("empty_image")
	}
	return data, nil
}

func sha256hex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// snapshotPhoto: userID restricts to an owner (similar search); version pins the content.
func snapshotPhoto(ctx context.Context, pool *pgxpool.Pool, root string, photoID int64, userID *int64, version *int32) (*Snapshot, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var owner, cv int32
	var ownerUUID, photoUUID, format string
	var sha *string
	err = tx.QueryRow(ctx, `SELECT user_id, content_version, content_sha256, COALESCE(photo_uuid,''), COALESCE(format,'') FROM photo WHERE photo_id=$1`, photoID).
		Scan(&owner, &cv, &sha, &photoUUID, &format)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && userID != nil && int64(owner) != *userID) {
		return nil, fail("photo_not_found", 404)
	}
	if err != nil {
		return nil, err
	}
	var enabled bool
	if err = tx.QueryRow(ctx, `SELECT ai_search_enabled, uuid FROM "user" WHERE user_id=$1 FOR KEY SHARE`, owner).Scan(&enabled, &ownerUUID); err != nil {
		return nil, fail("stale_content", 409)
	}
	if err = tx.QueryRow(ctx, `SELECT content_version, content_sha256 FROM photo WHERE photo_id=$1`, photoID).Scan(&cv, &sha); err != nil {
		return nil, fail("stale_content", 409)
	}
	if !enabled || (version != nil && cv != *version) {
		return nil, fail("stale_content", 409)
	}
	path, err := storage.Resolve(ctx, tx, root, ownerUUID, photoUUID, "original")
	if err != nil {
		return nil, err
	}
	previewPath := ""
	var hasPreview bool
	if err = tx.QueryRow(ctx, `SELECT coalesce((SELECT has_preview FROM photo_media WHERE photo_id=$1),false)`, photoID).Scan(&hasPreview); err != nil {
		return nil, err
	}
	if hasPreview && !isVideo(format) {
		previewPath, err = storage.Resolve(ctx, tx, root, ownerUUID, photoUUID, "preview")
		if err != nil {
			return nil, err
		}
	}
	// Release database locks before any remote read. Content hashes and the
	// consumer's version fence reject a replacement racing this snapshot.
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	if err = storage.FetchError(ctx, path); err != nil {
		return nil, fail("image_missing", 404)
	}
	f, err := storage.OpenFile(path)
	if err != nil {
		return nil, fail("image_missing", 404)
	}
	defer f.Close()

	snap := &Snapshot{UserID: int64(owner), Version: cv}
	expected := ""
	if sha != nil {
		expected = *sha
	}
	if isVideo(format) {
		snap.Hash, snap.Frames, err = snapshotVideo(ctx, f, expected)
		return snap, err
	}
	if previewPath != "" {
		hash := sha256.New()
		if _, err = io.Copy(hash, f); err != nil {
			return nil, err
		}
		snap.Hash = hex.EncodeToString(hash.Sum(nil))
	} else {
		data, e := readLimit(f, maxStoredImageBytes)
		if e != nil {
			return nil, e
		}
		snap.Data, snap.Hash = data, sha256hex(data)
	}
	if expected != "" && snap.Hash != expected {
		return nil, fail("content_hash_mismatch", 409)
	}
	if previewPath != "" {
		if err = storage.FetchError(ctx, previewPath); err != nil {
			return nil, fail("image_missing", 404)
		}
		preview, e := storage.OpenFile(previewPath)
		if e != nil {
			return nil, fail("image_missing", 404)
		}
		snap.Data, err = readLimit(preview, maxStoredImageBytes)
		preview.Close()
		if err != nil {
			return nil, err
		}
	}
	return snap, nil
}
