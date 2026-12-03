package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedTitleCorrectionPreservesCompatibleSeasonRating(t *testing.T) {
	db, admin, _, _ := testDB(t)
	ctx := context.Background()
	const source = "10000000-0000-4000-8000-000000000001"
	const target = "10000000-0000-4000-8000-000000000002"
	queueExec(t, admin, "UPDATE anime SET canonical_title='Synthetic duplicate',media_type='TV',release_year=2026 WHERE id IN ($1,$2)", source, target)
	queueExec(t, admin, `INSERT INTO data_sources(provider_key,display_name) VALUES('synthetic-season-relink','Synthetic season source')`)
	queueExec(t, admin, `INSERT INTO catalog_metadata(anime_id,source_id,payload,observed_at)
		SELECT a.id,s.id,jsonb_build_object('seasonNumber',2,'partNumber',CASE WHEN a.id=$1 THEN 1 ELSE 2 END),now()
		FROM anime a CROSS JOIN data_sources s WHERE a.id IN ($1,$2) AND s.provider_key='synthetic-season-relink'`, source, target)
	owner, err := db.Register(ctx, "season-relink@example.test", "synthetic-season-relink-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, owner.Token)
	repo := db.Repository(owner.Token)
	entry, err := repo.Add(ctx, source, "WATCHING", 0)
	if err != nil {
		t.Fatal(err)
	}
	score := 4
	rated, found, err := repo.SetSeasonRating(ctx, entry.ID, 1, &score)
	if err != nil || !found {
		t.Fatalf("set season rating: %t %v", found, err)
	}
	ratingJSON := func(anime string) string {
		t.Helper()
		var value string
		if err := admin.QueryRow(ctx, `SELECT (to_jsonb(r)-'anime_id')::text
			FROM user_ratings r WHERE user_id=$1 AND anime_id=$2 AND scope='SEASON'`, owner.User.ID, anime).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	original := ratingJSON(source)
	router := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	relink := func(consent bool, expected int, errorCode string) store.Entry {
		t.Helper()
		body, err := json.Marshal(map[string]any{
			"targetAnimeId": target, "expectedUpdatedAt": rated.UpdatedAt, "keepSeasonRating": consent,
		})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tracker/"+entry.ID+"/relink-watching", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+owner.Token)
		req.Header.Set("Content-Type", "application/json")
		reply := httptest.NewRecorder()
		router.ServeHTTP(reply, req)
		if reply.Code != expected || (errorCode != "" && !strings.Contains(reply.Body.String(), errorCode)) {
			t.Fatalf("relink status %d, want %d/%s: %s", reply.Code, expected, errorCode, reply.Body.String())
		}
		var moved store.Entry
		if expected == http.StatusOK && json.Unmarshal(reply.Body.Bytes(), &moved) != nil {
			t.Fatalf("invalid response: %s", reply.Body.String())
		}
		return moved
	}
	relink(false, http.StatusConflict, "watching_entry_changed")
	relink(true, http.StatusConflict, "relink_season_rating_incompatible")
	if ratingJSON(source) != original {
		t.Fatal("refusal changed the original season rating")
	}
	queueExec(t, admin, "UPDATE catalog_metadata SET payload=jsonb_set(payload,'{partNumber}','1') WHERE anime_id=$1", target)
	moved := relink(true, http.StatusOK, "")
	if moved.ID == entry.ID || moved.AnimeID != target || moved.SeasonRating != score || ratingJSON(target) != original {
		t.Fatalf("replacement lost original season rating: %+v", moved)
	}
}
