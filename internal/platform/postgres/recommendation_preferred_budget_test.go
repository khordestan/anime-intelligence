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

func TestAvoidedTraitsDoNotCrowdPreferredPersonalMatchAtBudget(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	const preferred = "10000000-0000-4000-8000-000000000003"
	const crowdFirst = "00000000-0000-4000-8000-000000000001"
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category) VALUES
		('synthetic.preferred','Synthetic preferred','SYNTHETIC'),
		('synthetic.avoid_a','Synthetic avoid A','SYNTHETIC'),
		('synthetic.avoid_b','Synthetic avoid B','SYNTHETIC')`)
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
		SELECT ('00000000-0000-4000-8000-' || lpad(n::text,12,'0'))::uuid, lpad(n::text,12,'0') || ' synthetic candidate'
		FROM generate_series(1,500) n`)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence)
		SELECT a.id,f.id,1,1,'CURATED','{"reference":"https://example.test/review"}'
		FROM anime a CROSS JOIN anime_features f
		WHERE (a.id::text LIKE '00000000-0000-4000-8000-%' AND f.feature_key IN ('synthetic.avoid_a','synthetic.avoid_b'))
		   OR ((a.id=$1 OR a.id=$2) AND f.feature_key='synthetic.preferred')`, preferred, crowdFirst)
	handler := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	for i, email := range []string{"mixed-preferences@example.test", "opposite-preferences@example.test"} {
		session, err := db.Register(ctx, email, "synthetic-personal-match-password")
		if err != nil {
			t.Fatal(err)
		}
		verifyAccount(t, db, session.Token)
		repo := db.Repository(session.Token)
		good, bad := 1.0, -1.0
		if i == 1 {
			good, bad = bad, good
		}
		for key, weight := range map[string]float64{
			"synthetic.preferred": good, "synthetic.avoid_a": bad, "synthetic.avoid_b": bad,
		} {
			if found, err := repo.SetFeaturePreference(ctx, key, &weight); err != nil || !found {
				t.Fatalf("could not set test preference: %v %v", found, err)
			}
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/recommendations?limit=1", nil)
		req.Header.Set("Authorization", "Bearer "+session.Token)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		var matches postgres.PersonalMatches
		want := preferred
		if i == 1 {
			want = "00000000-0000-4000-8000-000000000002"
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &matches) != nil ||
			matches.CandidateLimit != 500 || len(matches.Items) != 1 || matches.Items[0].AnimeID != want ||
			matches.Items[0].Score != 100 {
			t.Fatalf("owner %d: preferred evidence did not survive the 500-title limit: %d %s", i+1, w.Code, w.Body)
		}
	}
}
