package postgres_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestStyleFilterDeduplicatesMatchingFeatureLabelsBeforePaging(t *testing.T) {
	db, owner, _, _ := testDB(t)
	const a = "30000000-0000-4000-8000-000000000671"
	const b = "30000000-0000-4000-8000-000000000672"
	const hidden = "30000000-0000-4000-8000-000000000673"
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title)
	  VALUES($1,'Synthetic Style A'),($2,'Synthetic Style B'),($3,'Synthetic Style Hidden')`, a, b, hidden)
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category)
	  VALUES('fixture.style_one','Synthetic Shared Style','POWER'),
	        ('fixture.style_two',' synthetic shared style ','POWER')`)
	queueExec(t, owner, `INSERT INTO anime_feature_observations
	  (anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
	  SELECT t.anime_id,f.id,o.value,1,o.kind,'{"reference":"https://example.test/fixture-style"}',now()-o.age
	  FROM (VALUES ($1::uuid),($2::uuid),($3::uuid)) t(anime_id)
	  CROSS JOIN anime_features f
	  CROSS JOIN (VALUES (1,'CURATED',interval '4 days'),(0,'CURATED',interval '3 days'),
	    (1,'MODEL',interval '2 days')) o(value,kind,age)
	  WHERE f.feature_key IN ('fixture.style_one','fixture.style_two')
	    AND (o.age=interval '4 days' OR t.anime_id=$3 OR
	      (t.anime_id=$2 AND f.feature_key='fixture.style_one'))`, a, b, hidden)

	h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	search := func(t *testing.T, cursor string) (string, string) {
		t.Helper()
		w := httptest.NewRecorder()
		q := url.Values{"style": {"sYnThEtIc Shared Style"}, "limit": {"1"}, "cursor": {cursor}}
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/anime?"+q.Encode(), nil))
		var page struct {
			Items      []store.Anime
			NextCursor string
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &page) != nil || len(page.Items) != 1 {
			t.Fatalf("style page %d: %s", w.Code, w.Body)
		}
		return page.Items[0].ID, page.NextCursor
	}
	checkPages := func(t *testing.T) {
		t.Helper()
		id, cursor := search(t, "start")
		if id != a || strings.TrimSpace(cursor) == "" {
			t.Fatalf("first style page: %s %q", id, cursor)
		}
		if id, cursor = search(t, cursor); id != b || cursor != "" {
			t.Fatalf("second style page duplicated a title or let a withdrawal through: %s %q", id, cursor)
		}
	}
	t.Run("narrow", checkPages)
	// Keep both cursor pages above the wide-plan cutoff without adding
	// any expected style results.
	queueExec(t, owner, `INSERT INTO anime(canonical_title)
	  SELECT 'Synthetic Z style decoy '||n FROM generate_series(1,100) n`)
	t.Run("wide", checkPages)
}
