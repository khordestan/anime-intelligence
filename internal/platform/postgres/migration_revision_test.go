package postgres_test

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/migrations"
)

// A database migrated before the 2026-12-14 revision recorded the original
// checksums and carries the function-level projection setting. It must keep
// starting, and migration 000078 must bring its functions in line with a
// fresh install.
func TestRevisedMigrationsAcceptLegacyLedgerAndConverge(t *testing.T) {
	_, owner, ownerDSN, _ := testDB(t)
	ctx := context.Background()
	functions := func() int {
		t.Helper()
		var n int
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE n.nspname='public' AND EXISTS(SELECT 1 FROM unnest(p.proconfig) c WHERE c LIKE 'app.%')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := functions(); n != 0 {
		t.Fatal("fresh install attached app settings to functions", n)
	}

	// Only a superuser can recreate the legacy state.
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = target.Path
	admin, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err = admin.Exec(ctx, `UPDATE schema_migrations SET sha256='e4f3653ad8fdba932a1d9824095a0c20bcc5b38f66c807872cbacc9001fd41b8'
 WHERE name='000033_reviewed_metadata_merge.up.sql'`); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, `ALTER FUNCTION review_catalog_metadata_merge(uuid,uuid,uuid[],text,text,boolean)
 SET app.catalog_metadata_projection = '1'`); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, `DELETE FROM schema_migrations WHERE name='000078_drop_function_projection_marker.up.sql'`); err != nil {
		t.Fatal(err)
	}
	if n := functions(); n != 1 {
		t.Fatal("legacy setting not recreated", n)
	}
	if err = migrations.Apply(ctx, admin); err != nil {
		t.Fatal("legacy ledger rejected:", err)
	}
	if n := functions(); n != 0 {
		t.Fatal("migration 000078 left the legacy setting", n)
	}
	if err = migrations.Apply(ctx, owner); err != nil {
		t.Fatal("converged database rejected by its owner:", err)
	}

	// The allowance covers only the recorded original text.
	if _, err = admin.Exec(ctx, `UPDATE schema_migrations SET sha256=repeat('0',64) WHERE name='000033_reviewed_metadata_merge.up.sql'`); err != nil {
		t.Fatal(err)
	}
	if err = migrations.Apply(ctx, owner); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatal("unreviewed checksum accepted", err)
	}
}
