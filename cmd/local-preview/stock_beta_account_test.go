package main

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

type stockBetaCall func(method, path, token string, body any, status int, out any)

// Exercise the stock HTTP account lifecycle after the stock release
// rehearsal, with its two disposable verified owners. The optional browser
// erases the first account; the same endpoint is used in the CLI-only run.
func checkStockBetaAccountLifecycle(ctx context.Context, t *testing.T, admin *pgx.Conn, owners []stockBetaOwner, season string, call stockBetaCall, erase, restart func()) {
	t.Helper()
	first, survivor := owners[0], owners[1]
	call("GET", "/auth/export", "", nil, 401, nil)
	call("DELETE", "/auth/account", "", map[string]string{"password": first.Password}, 401, nil)

	// A second independent login for the erased owner must die too.
	var extra postgres.Session
	call("POST", "/auth/login", "", map[string]string{"email": first.Email, "password": first.Password}, 200, &extra)
	if extra.Token == "" || extra.Token == first.Token || extra.User.Email != first.Email {
		t.Fatal("account lifecycle requires a distinct current session")
	}
	for i, o := range owners {
		var n struct{ UpdatedAt time.Time }
		call("GET", "/tracker/"+o.EntryID+"/notes", o.Token, nil, 200, &n)
		if n.UpdatedAt.IsZero() {
			t.Fatal("private note has no save condition")
		}
		call("PUT", "/tracker/"+o.EntryID+"/notes", o.Token,
			map[string]any{"notes": stockBetaNote(owners[i].Email), "expectedUpdatedAt": n.UpdatedAt}, 200, nil)
	}
	call("DELETE", "/auth/account", first.Token,
		map[string]string{"password": first.Password, "userId": "not-a-target"}, 400, nil)
	call("DELETE", "/auth/account", first.Token, map[string]string{"password": "intentionally-wrong-synthetic-password"}, 401, nil)

	export := func(o, other stockBetaOwner) postgres.AccountExport {
		t.Helper()
		var raw json.RawMessage
		call("GET", "/auth/export", o.Token, nil, 200, &raw)
		var data postgres.AccountExport
		if err := json.Unmarshal(raw, &data); err != nil || data.SchemaVersion != 1 || data.ExportedAt.IsZero() ||
			data.User.Email != o.Email || !data.User.EmailVerified || data.User.ID == "" ||
			len(data.Data) != 12 {
			t.Fatal("stock export has the wrong private owner or resource manifest")
		}
		for _, hidden := range []string{o.Password, o.Token, extra.Token, other.Email, other.EntryID, other.Password,
			"password_hash", "token_digest", "locked_until", "failed_login_count"} {
			if bytes.Contains(raw, []byte(hidden)) {
				t.Fatal("stock export contained foreign account data or authentication details")
			}
		}
		type trackerRow struct {
			ID      string
			UserID  string `json:"user_id"`
			AnimeID string `json:"anime_id"`
			Notes   string
		}
		var tracker []trackerRow
		var progress []struct {
			UserID  string `json:"user_id"`
			AnimeID string `json:"anime_id"`
			Numbers []int  `json:"watched_episode_numbers"`
		}
		if err := json.Unmarshal(data.Data["tracker"], &tracker); err != nil || len(tracker) != 2 ||
			!slices.ContainsFunc(tracker, func(row trackerRow) bool {
				return row.ID == o.EntryID && row.UserID == data.User.ID && row.AnimeID == season && row.Notes == stockBetaNote(o.Email)
			}) {
			t.Fatal("stock export did not include that owner's exact private note")
		}
		if err := json.Unmarshal(data.Data["progress"], &progress); err != nil || len(progress) != 2 {
			t.Fatal("stock export lost exact progress rows")
		}
		found := false
		for _, row := range progress {
			if row.UserID != data.User.ID {
				t.Fatal("exported progress crossed owners")
			}
			if row.AnimeID == season && slices.Equal(row.Numbers, o.Numbers) {
				found = true
			}
		}
		if !found {
			t.Fatal("stock export lost exact watched episode numbers")
		}
		var notices []struct {
			UserID    string    `json:"user_id"`
			CreatedAt time.Time `json:"created_at"`
		}
		wantNotices := 0
		if o.Email == first.Email {
			wantNotices = 1
		}
		if err := json.Unmarshal(data.Data["notifications"], &notices); err != nil || len(notices) != wantNotices ||
			len(notices) == 1 && (notices[0].UserID != data.User.ID || notices[0].CreatedAt.IsZero()) {
			t.Fatal("stock export did not preserve the owner's own notification count")
		}
		return data
	}
	before := export(first, survivor)
	kept := export(survivor, first)
	if before.User.ID != extra.User.ID || before.User.ID == kept.User.ID {
		t.Fatal("stock rehearsal did not bind two separate owners")
	}
	erase()
	restart()
	for _, stale := range []string{first.Token, extra.Token} {
		call("GET", "/auth/me", stale, nil, 401, nil)
		call("GET", "/auth/export", stale, nil, 401, nil)
	}
	call("POST", "/auth/login", "", map[string]string{"email": first.Email, "password": first.Password}, 401, nil)
	after := export(survivor, first)
	for key, value := range kept.Data {
		if !bytes.Equal(value, after.Data[key]) {
			t.Fatal("stock deletion changed the surviving account export")
		}
	}
	var privateRows, publicEvents int
	if err := admin.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM users WHERE id=$1) +
		(SELECT count(*) FROM auth_sessions WHERE user_id=$1) +
		(SELECT count(*) FROM auth_challenges WHERE user_id=$1) +
		(SELECT count(*) FROM user_anime WHERE user_id=$1) +
		(SELECT count(*) FROM watch_progress WHERE user_id=$1) +
		(SELECT count(*) FROM watch_cycles WHERE user_id=$1) +
		(SELECT count(*) FROM user_ratings WHERE user_id=$1) +
		(SELECT count(*) FROM user_follows WHERE user_id=$1) +
		(SELECT count(*) FROM notifications WHERE user_id=$1),
		(SELECT count(*) FROM domain_events WHERE event_type IN ('EPISODE_RELEASED','EPISODE_RELEASE_RETRACTED'))`,
		before.User.ID).Scan(&privateRows, &publicEvents); err != nil || privateRows != 0 || publicEvents != 2 {
		t.Fatal("stock deletion did not erase owned rows while preserving shared release history")
	}
	t.Log("stock API: exact private exports, password-confirmed synthetic deletion, all sessions denied after restart, other owner and shared history intact")
}

func stockBetaNote(email string) string {
	return "Synthetic private stock-rehearsal note for " + email
}
