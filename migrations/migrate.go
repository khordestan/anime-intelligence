// Package migrations embeds the reviewed schema and applies it transactionally.
package migrations

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"sort"

	"github.com/jackc/pgx/v5"
)

//go:embed *.up.sql
var scripts embed.FS

// revisedMigrations holds the only accepted checksums for migrations that were
// edited after release. On 2026-12-14 the project owner approved one revision:
// each listed file lost a function-level `SET app.catalog_metadata_projection
// = '1'` clause. PostgreSQL 15 and later lets only a superuser attach a custom
// setting to a function, and managed hosts provide no superuser. The clause
// was redundant, because the projection guard already admits the table
// owner's role. Databases that applied the original text keep working, and
// migration 000078 removes the clause from them. Never add an entry to
// silence an unreviewed change.
var revisedMigrations = map[string]string{
	"000033_reviewed_metadata_merge.up.sql":                  "e4f3653ad8fdba932a1d9824095a0c20bcc5b38f66c807872cbacc9001fd41b8",
	"000034_catalog_merge_preview_dependencies.up.sql":       "fe9366f89f540aa1349256d0d2c17750b2c77c88de5979ca238573d554e20d1f",
	"000048_retain_season_announcement.up.sql":               "9b215cdf9ff92051e6ddd1876a5d79670ce4d435e2a4f5504212b1110eb7f85d",
	"000049_retain_corrected_cancellation.up.sql":            "03e186a89d8ba70abcd2babd4d0b64b0280e38bbded59190dd9fb24671e7a07b",
	"000050_retain_active_cancellation.up.sql":               "1420403b1ff7688601643a02cbf3e8fe62046e47719a1925c39453c907bd0cf2",
	"000051_retain_metadata_predictions.up.sql":              "a1011a93a4d61e45cf51767dce3da76c9f47d0a0f11b7a72267ef277534ec330",
	"000052_retain_metadata_release_history.up.sql":          "99ab8841082302f19344b96d048e10d16bed22d5adcf6e1d8504f14b05a7357b",
	"000053_retain_reviewed_label.up.sql":                    "848693522ea1baccb0a4aed6cc06a6fd89776db498a57c7f9cb3e811cd438190",
	"000054_retain_reviewed_fields.up.sql":                   "8997dac47d5f987f3bffc54b15bf134575f03cb14843f34eaab7baa2e68cee03",
	"000062_merge_redirected_metadata.up.sql":                "78d932e8776bb887a44e80ebaf2bad33bc46498f0bad1fed4c7c43669d77c3c4",
	"000067_retain_retracted_release_metadata.up.sql":        "4c42edfcbef22e6c746a0e672521dd331115f8a0ef76ad6c26481182793aad97",
	"000068_retain_schedule_notices_with_retractions.up.sql": "ef097377ed0cc779e498194866c743c4574d44c2b48049f11751494f453a1794",
	"000069_retain_delay_notices_with_retractions.up.sql":    "54518a8e5bc851cd4cb0b507bb2ea1226f15abd83511e0aa9403eb5639a49639",
}

// Apply uses a dedicated connection and one transaction for schema and ledger.
// Migration credentials must be separate from the restricted API runtime role.
func Apply(ctx context.Context, conn *pgx.Conn) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(742019683)`); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations(name text PRIMARY KEY,sha256 text NOT NULL,applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	names, err := fs.Glob(scripts, "*.up.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	rows, err := tx.Query(ctx, `SELECT name,sha256 FROM schema_migrations ORDER BY name`)
	if err != nil {
		return err
	}
	applied := map[string]string{}
	for rows.Next() {
		var n, h string
		if err = rows.Scan(&n, &h); err != nil {
			rows.Close()
			return err
		}
		applied[n] = h
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	known := map[string]bool{}
	for _, n := range names {
		known[n] = true
	}
	for n := range applied {
		if !known[n] {
			return fmt.Errorf("unknown applied migration %s", n)
		}
	}
	missing := false
	for _, name := range names {
		sql, err := scripts.ReadFile(name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(sql)
		digest := hex.EncodeToString(sum[:])
		if old, ok := applied[name]; ok {
			if old != digest && revisedMigrations[name] != old {
				return fmt.Errorf("migration checksum mismatch: %s", name)
			}
			if missing {
				return fmt.Errorf("migration history has a gap before %s", name)
			}
			continue
		}
		missing = true
		if _, err = tx.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO schema_migrations(name,sha256) VALUES($1,$2)`, name, digest); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
