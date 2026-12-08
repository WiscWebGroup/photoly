package migrations

import (
	"context"
	"database/sql"
	"os"
	"testing"
)

func TestProgressiveScanUpgrade(t *testing.T) {
	dsn := os.Getenv("PHOTOLY_TEST_PROGRESSIVE_UPGRADE_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable upgrade database")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	p, err := provider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.UpTo(ctx, 21); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO user_group(id,name,is_default) VALUES(997,'progressive-upgrade',false); INSERT INTO "user"(user_id,uuid,user_name,email,role,group_id) VALUES(997,'progressive-upgrade','upgrade','progressive-upgrade@example.test','user',997); INSERT INTO namespace(ns_id,ns_name,ns_parent_id,user_id) VALUES(997,'/',-1,997); INSERT INTO photo(photo_id,photo_uuid,photo_name,format,ns_id,user_id,token) VALUES(997,'kept-photo','kept','jpg',997,997,'kept-share'); INSERT INTO photo_media(photo_id,live,has_preview) VALUES(997,true,true)`); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var uuid, token string
	var live, preview bool
	var identifier *string
	if err = db.QueryRowContext(ctx, `SELECT p.photo_uuid,p.token,m.live,m.has_preview,m.content_identifier FROM photo p JOIN photo_media m USING(photo_id) WHERE p.photo_id=997`).Scan(&uuid, &token, &live, &preview, &identifier); err != nil {
		t.Fatal(err)
	}
	if uuid != "kept-photo" || token != "kept-share" || !live || !preview || identifier != nil {
		t.Fatal("upgrade changed existing media")
	}
}
