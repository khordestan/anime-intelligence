package postgres_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

func TestWithdrawnCuratedFeaturesDoNotConsumePersonalMatchBudget(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	const key = "synthetic.current_recommendation"
	const retained = "10000000-0000-4000-8000-000000000003"
	const withdrawn = "10000000-0000-4000-8000-000000000002"
	const rated = "10000000-0000-4000-8000-000000000001"
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category) VALUES ($1,'Synthetic recommendation','SYNTHETIC')`, key)
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
		SELECT ('00000000-0000-4000-8000-' || lpad(n::text,12,'0'))::uuid, 'Withdrawn title ' || n
		FROM generate_series(1,500) n`)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		SELECT a.id,f.id,1,1,'CURATED','{"reference":"https://example.test/initial"}', now()-interval '2 days'
		FROM anime a CROSS JOIN anime_features f
		WHERE f.feature_key=$1 AND (a.id::text LIKE '00000000-0000-4000-8000-%' OR a.id IN ($2,$3,$4))`, key, rated, withdrawn, retained)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		SELECT a.id,f.id,0,1,'CURATED','{"reference":"https://example.test/review"}', now()-interval '1 day'
		FROM anime a CROSS JOIN anime_features f
		WHERE f.feature_key=$1 AND (a.id::text LIKE '00000000-0000-4000-8000-%' OR a.id=$2)`, key, withdrawn)
	// A later ineligible model row cannot undo a curated withdrawal or hide a
	// positive observation on a different title.
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence)
		SELECT v.anime,f.id,v.value,1,'MODEL','{"reference":"https://example.test/unreviewed"}'
		FROM (VALUES ($2::uuid, 1),($3::uuid, 0)) v(anime,value)
		CROSS JOIN anime_features f WHERE f.feature_key=$1`, key, withdrawn, retained)

	session, err := db.Register(ctx, "correction-fixture@example.test", "synthetic-correction-password")
	if err != nil {
		t.Fatal(err)
	}
	verifyAccount(t, db, session.Token)
	repo := db.Repository(session.Token)
	for _, id := range []string{rated, withdrawn} {
		if _, err := repo.Add(ctx, id, "COMPLETED", 1); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.Rate(ctx, id, 5); err != nil || !ok {
			t.Fatalf("rate %s: %v, %v", id, ok, err)
		}
	}
	handler := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/recommendations?limit=20", nil)
	req.Header.Set("Authorization", "Bearer "+session.Token)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	var got postgres.PersonalMatches
	if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &got) != nil {
		t.Fatalf("unexpected recommendations HTTP response: %d %s", resp.Code, resp.Body)
	}
	if got.CandidateLimit != 500 || len(got.Items) != 1 || got.Items[0].AnimeID != retained {
		t.Fatalf("current evidence did not reach ranking: %d items (limit %d)", len(got.Items), got.CandidateLimit)
	}
	if len(got.Profile) != 1 || got.Profile[0].Key != key || got.Profile[0].Inferred == nil ||
		got.Profile[0].Inferred.RatingCount != 1 || len(got.Profile[0].Inferred.RatingExamples) != 1 ||
		got.Profile[0].Inferred.RatingExamples[0].AnimeID != rated {
		t.Fatalf("withdrawn feature affected rating explanations: %+v", got.Profile)
	}
}
