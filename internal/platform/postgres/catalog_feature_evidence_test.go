package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestCatalogAnalystCuratedFeatureEligibilityAndBound(t *testing.T) {
	db, owner, _, _ := testDB(t)
	const anime = "10000000-0000-4000-8000-000000000001"
	now := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Minute)
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category)
		SELECT 'synthetic.extra.'||n,'Synthetic extra '||n,'synthetic' FROM generate_series(1,21) n`)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		SELECT $1,id,0.5,0.5,'CURATED','{"reference":"https://example.test/secret-reference"}',$2
		FROM anime_features WHERE feature_key LIKE 'synthetic.extra.%'`, anime, now)
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category,spoiler_sensitive,active)
		VALUES ('synthetic.reviewed','Synthetic reviewed','synthetic',false,true),
		       ('synthetic.model','Hidden model feature','synthetic',false,true),
		       ('synthetic.spoiler','Hidden ending feature','synthetic',true,true),
		       ('synthetic.inactive','Hidden inactive feature','synthetic',false,false),
		       ('synthetic.retracted','Hidden removed feature','synthetic',false,true),
		       ('synthetic.unreferenced','Hidden unreferenced feature','synthetic',false,true),
		       ('synthetic.future','Hidden future feature','synthetic',false,true)`)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		SELECT $1,f.id, v.value, v.confidence, v.kind, jsonb_build_object('reference', v.reference, 'review', 'Hidden prose'),
			$2::timestamptz+v.offset_minutes*interval '1 minute'
		FROM (VALUES
			('synthetic.reviewed',1,0.8,'CURATED','https://example.test/secret-reference',-5),
			('synthetic.reviewed',1,0.9,'CURATED','https://example.test/secret-reference',0),
			('synthetic.model',1,1,'MODEL','https://example.test/secret-reference',0),
			('synthetic.spoiler',1,1,'CURATED','https://example.test/secret-reference',0),
			('synthetic.inactive',1,1,'CURATED','https://example.test/secret-reference',0),
			('synthetic.retracted',1,1,'CURATED','https://example.test/secret-reference',-5),
			('synthetic.retracted',0,1,'CURATED','https://example.test/secret-reference',0),
			('synthetic.unreferenced',1,1,'CURATED','',0),
			('synthetic.future',1,1,'CURATED','https://example.test/secret-reference',5)
		) v(key,value,confidence,kind,reference,offset_minutes)
		JOIN anime_features f ON f.feature_key=v.key`, anime, now)

	h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	for _, label := range []string{"Hidden model feature", "Hidden ending feature", "Hidden inactive feature", "Hidden removed feature", "Hidden unreferenced feature", "Hidden future feature"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime?style="+url.QueryEscape(label), nil))
		var findings struct{ Items []store.Anime }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &findings) != nil || len(findings.Items) != 0 {
			t.Fatalf("excluded style matched public search %q: %d %s", label, w.Code, w.Body)
		}
	}
	facets := httptest.NewRecorder()
	h.ServeHTTP(facets, httptest.NewRequest("GET", "/api/v1/anime/facets?field=styles&prefix=Hidden", nil))
	var labels store.CatalogFacetPage
	if facets.Code != 200 || json.Unmarshal(facets.Body.Bytes(), &labels) != nil || len(labels.Items) != 0 || labels.HasMore {
		t.Fatalf("excluded style appeared in public suggestions: %d %s", facets.Code, facets.Body)
	}
	details := httptest.NewRecorder()
	h.ServeHTTP(details, httptest.NewRequest("GET", "/api/v1/anime/"+anime+"/details", nil))
	var public struct {
		CuratedFeatures          []store.CuratedCatalogFeature
		CuratedFeaturesTruncated bool
	}
	if details.Code != 200 || json.Unmarshal(details.Body.Bytes(), &public) != nil ||
		!public.CuratedFeaturesTruncated || len(public.CuratedFeatures) != 20 ||
		public.CuratedFeatures[0].Key != "synthetic.reviewed" || public.CuratedFeatures[0].Confidence != 0.9 ||
		!public.CuratedFeatures[0].ObservedAt.Equal(now) {
		t.Fatalf("unexpected details evidence: %d %s", details.Code, details.Body.String())
	}
	for _, blocked := range []string{"Hidden", "secret-reference", "synthetic.retracted", "synthetic.unreferenced"} {
		if strings.Contains(details.Body.String(), blocked) {
			t.Fatalf("excluded feature or source details in public response: %q", blocked)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/analysis/catalog",
		strings.NewReader(`{"topics":["curatedFeatures"],"animeIds":["`+anime+`"]}`)))
	var response struct {
		Items []struct {
			Evidence []struct {
				Field           string
				Truncated       bool
				CuratedFeatures []store.CuratedCatalogFeature
			}
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil ||
		len(response.Items) != 1 || len(response.Items[0].Evidence) != 1 {
		t.Fatalf("unexpected curated facts response: %d %s", w.Code, w.Body)
	}
	fact := response.Items[0].Evidence[0]
	if !fact.Truncated || fact.Field != "curatedFeatures" || len(fact.CuratedFeatures) != 20 ||
		fact.CuratedFeatures[0].Key != "synthetic.reviewed" || fact.CuratedFeatures[0].Confidence != 0.9 ||
		!fact.CuratedFeatures[0].ObservedAt.Equal(now) {
		t.Fatalf("unexpected curated evidence: %+v", fact)
	}
	for _, blocked := range []string{"Hidden", "secret-reference", "synthetic.retracted", "synthetic.unreferenced"} {
		if strings.Contains(w.Body.String(), blocked) {
			t.Fatalf("excluded feature or source details in analyst response: %q", blocked)
		}
	}
}

func TestCatalogPublicStyleReferencesUseOnlyCurrentExplicitReview(t *testing.T) {
	db, owner, _, _ := testDB(t)
	const anime = "10000000-0000-4000-8000-000000000001"
	now := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Minute)
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category,spoiler_sensitive,active)
		VALUES ('synthetic.publish','Synthetic public','synthetic',false,true),
		       ('synthetic.superseded','Synthetic superseded','synthetic',false,true),
		       ('synthetic.withdrawn','Synthetic withdrawn','synthetic',false,true),
		       ('synthetic.unmarked','Synthetic unmarked','synthetic',false,true),
		       ('synthetic.preview','Synthetic preview','synthetic',false,true),
		       ('synthetic.spoil','Synthetic hidden','synthetic',true,true),
		       ('synthetic.invalid','Synthetic invalid','synthetic',false,true)`)
	queueExec(t, owner, `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
		SELECT $1,f.id,v.value,1,'CURATED',jsonb_build_object('reference',v.reference,'publishReference',v.publish,'review','editor-only prose'),
			$2::timestamptz+v.offset_minutes*interval '1 minute'
		FROM (VALUES
			('synthetic.publish',1,'https://example.com/exact-public-source','true'::jsonb,0),
			('synthetic.superseded',1,'https://example.com/superseded-source','true'::jsonb,-5),
			('synthetic.superseded',1,'https://example.com/private-source','false'::jsonb,0),
			('synthetic.withdrawn',1,'https://example.com/withdrawn-source','true'::jsonb,-5),
			('synthetic.withdrawn',0,'https://example.com/withdrawal-source','false'::jsonb,0),
			('synthetic.unmarked',1,'https://example.com/string-flag-source','"true"'::jsonb,0),
			('synthetic.preview',1,'https://docs.local/local-notes','true'::jsonb,0),
			('synthetic.spoil',1,'https://example.com/spoiler-source','true'::jsonb,0),
			('synthetic.invalid',1,'https://example.com/unpublished?draft=1','true'::jsonb,0)
		) v(key,value,reference,publish,offset_minutes)
		JOIN anime_features f ON f.feature_key=v.key`, anime, now)

	h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	for _, test := range []struct{ method, path, body string }{
		{"GET", "/api/v1/anime/" + anime + "/details", ""},
		{"POST", "/api/v1/analysis/catalog", `{"topics":["curatedFeatures"],"animeIds":["` + anime + `"]}`},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(test.method, test.path, strings.NewReader(test.body)))
		body := w.Body.String()
		if w.Code != 200 || strings.Count(body, `"publicReference":"https://example.com/exact-public-source"`) != 1 {
			t.Fatalf("expected exactly one explicitly public citation in %s: %d %s", test.path, w.Code, body)
		}
		for _, hidden := range []string{"editor-only", "superseded-source", "private-source", "withdrawn-source", "withdrawal-source",
			"string-flag-source", "local-notes", "spoiler-source", "unpublished", "Synthetic hidden", "Synthetic withdrawn"} {
			if strings.Contains(body, hidden) {
				t.Fatalf("non-public evidence in %s: %s", test.path, hidden)
			}
		}
	}
}

func TestPublishedStyleImportPreservesExplicitDecisionOnReplay(t *testing.T) {
	db, owner, _, _ := testDB(t)
	ctx := context.Background()
	const anime = "10000000-0000-4000-8000-000000000001"
	now := time.Now().UTC().Truncate(time.Microsecond)
	queueExec(t, owner, `INSERT INTO anime_features(feature_key,display_name,category)
		VALUES ('synthetic.publish-import','Released style source','synthetic')`)
	positive := 1.0
	record := curation.Record{AnimeID: anime, FeatureKey: "synthetic.publish-import", Value: &positive, Confidence: &positive,
		Reference: "https://example.com/public-publisher", PublishReference: true}
	snapshot := curation.Snapshot{Version: 1, ObservedAt: now.Add(-time.Minute), Records: []curation.Record{record}}
	for i, want := range []curation.Result{{Inserted: 1}, {Unchanged: 1}} {
		if got, err := curation.Apply(ctx, owner, snapshot, now); err != nil || got != want {
			t.Fatalf("import %d: %+v %v", i, got, err)
		}
	}
	snapshot.Records[0].PublishReference = false
	if _, err := curation.Apply(ctx, owner, snapshot, now); !errors.Is(err, curation.ErrConflict) {
		t.Fatalf("same-time publication change must conflict: %v", err)
	}
	h := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	details := func() string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime/"+anime+"/details", nil))
		if w.Code != 200 {
			t.Fatalf("details status %d", w.Code)
		}
		return w.Body.String()
	}
	if !strings.Contains(details(), `"publicReference":"https://example.com/public-publisher"`) {
		t.Fatal("explicit curator decision did not reach restricted catalog")
	}
	snapshot.ObservedAt = now
	if got, err := curation.Apply(ctx, owner, snapshot, now); err != nil || got.Inserted != 1 {
		t.Fatalf("could not append an unmarked review: %+v %v", got, err)
	}
	body := details()
	if !strings.Contains(body, "Released style source") || strings.Contains(body, "public-publisher") {
		t.Fatalf("unmarked successor must keep the style but hide citation: %s", body)
	}
}
