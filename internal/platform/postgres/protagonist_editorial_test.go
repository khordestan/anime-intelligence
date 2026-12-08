package postgres_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedSeasonOneProtagonistPremises(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	const dir = "../../../docs/evidence/protagonist-premises/"
	const overlord = "30000000-0000-4000-8000-000000000681"
	const eminence = "30000000-0000-4000-8000-000000000682"
	const mashle = "30000000-0000-4000-8000-000000000683"
	keys := []struct {
		id, external string
		features     []string
	}{
		{overlord, "overlord-s1", []string{"power.magic", "protagonist.overpowered", "world.dark_fantasy"}},
		{eminence, "eminence-in-shadow-s1", []string{"power.magic", "protagonist.hidden_identity", "protagonist.overpowered", "tone.comedic"}},
		{mashle, "mashle-s1", []string{"power.magic", "protagonist.hidden_identity", "protagonist.overpowered", "tone.comedic"}},
	}
	now := time.Now().UTC()
	catFile, err := os.Open(dir + "catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	defer catFile.Close()
	cat, err := feed.Decode(catFile, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Titles) != len(keys) {
		t.Fatalf("unexpected season-one fixture size: %d", len(cat.Titles))
	}
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
	  VALUES($1,'Offline premise acceptance',true,'https://example.test/fixture')`, cat.Provider)
	for i, key := range keys {
		if cat.Titles[i].ExternalID != key.external || cat.Titles[i].SeasonNumber != 1 {
			t.Fatalf("unexpected fixture scope: %+v", cat.Titles[i])
		}
		queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,$2)", key.id, cat.Titles[i].Title)
		queueExec(t, owner, "INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)", key.id, cat.Provider, key.external)
	}
	if _, err := catalogsync.Import(ctx, owner, cat, now); err != nil {
		t.Fatal(err)
	}

	featureFile, err := os.Open(dir + "features.json")
	if err != nil {
		t.Fatal(err)
	}
	defer featureFile.Close()
	features, err := curation.Decode(featureFile, now)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	name := u.User.Username() + "_premise_curator"
	role := pgx.Identifier{name}.Sanitize()
	grants, err := os.ReadFile("../../../deployments/curator-role.sql")
	if err != nil {
		t.Fatal(err)
	}
	queueExec(t, owner, strings.ReplaceAll(string(grants), "anime_curator", role))
	t.Cleanup(func() {
		_, _ = owner.Exec(ctx, "DROP OWNED BY "+role)
		_, _ = owner.Exec(ctx, "DROP ROLE "+role)
	})
	password, _ := u.User.Password()
	queueExec(t, owner, "ALTER ROLE "+role+" PASSWORD '"+password+"'")
	u.User = url.UserPassword(name, password)
	curator, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer curator.Close(ctx)
	if err := catalogsync.CheckWriter(ctx, curator); err != nil {
		t.Fatal(err)
	}
	if got, err := curation.Apply(ctx, curator, features, now); err != nil || got.Inserted != 11 {
		t.Fatalf("curated import: %+v %v", got, err)
	}
	if got, err := curation.Apply(ctx, curator, features, now); err != nil || got.Inserted != 0 || got.Unchanged != 11 {
		t.Fatalf("curated replay: %+v %v", got, err)
	}

	handler := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		handler.ServeHTTP(w, req)
		return w
	}
	for i, key := range keys {
		w := call(http.MethodGet, "/api/v1/anime/"+key.id+"/details", "", "")
		var detail store.CatalogDetails
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &detail) != nil ||
			detail.Anime.ID != key.id || detail.Anime.Title != cat.Titles[i].Title || detail.SeasonNumber != 1 {
			t.Fatalf("exact public details: %d %s", w.Code, w.Body)
		}
		var actual []string
		for _, f := range detail.CuratedFeatures {
			actual = append(actual, f.Key)
		}
		slices.Sort(actual)
		if !slices.Equal(actual, key.features) || strings.Contains(w.Body.String(), "overlord-anime.com") ||
			strings.Contains(w.Body.String(), "shadow-garden.jp") || strings.Contains(w.Body.String(), "mashleanime.com") {
			t.Fatalf("reviewed styles or disclosure on %s: %v", key.id, actual)
		}
	}
	for _, spec := range []struct {
		label string
		ids   []string
	}{
		{"Overpowered protagonist", []string{overlord, eminence, mashle}},
		{"Magic system", []string{overlord, eminence, mashle}},
		{"Dark fantasy", []string{overlord}},
		{"Hidden identity", []string{eminence, mashle}},
		{"Comedy-forward", []string{eminence, mashle}},
		{"Leveling system", nil},
	} {
		w := call(http.MethodGet, "/api/v1/anime?style="+url.QueryEscape(spec.label), "", "")
		var page struct{ Items []store.Anime }
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &page) != nil {
			t.Fatalf("style %s: %d %s", spec.label, w.Code, w.Body)
		}
		var ids []string
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, spec.ids) {
			t.Fatalf("%s got %v want %v", spec.label, ids, spec.ids)
		}
	}

	for _, spec := range []struct {
		key, email string
		ids        []string
	}{
		{"world.dark_fantasy", "premise-dark@example.test", []string{overlord}},
		{"tone.comedic", "premise-comedy@example.test", []string{eminence, mashle}},
	} {
		account, err := db.Register(ctx, spec.email, "synthetic-premise-profile-password")
		if err != nil {
			t.Fatal(err)
		}
		verifyAccount(t, db, account.Token)
		w := call(http.MethodPut, "/api/v1/preferences/"+spec.key, account.Token, `{"weight":1}`)
		if w.Code != http.StatusNoContent {
			t.Fatalf("declared preference: %d %s", w.Code, w.Body)
		}
		w = call(http.MethodGet, "/api/v1/recommendations?limit=10", account.Token, "")
		var match postgres.PersonalMatches
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &match) != nil || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("private matches: %d %s", w.Code, w.Body)
		}
		var ids []string
		for _, item := range match.Items {
			ids = append(ids, item.AnimeID)
		}
		slices.Sort(ids)
		if !slices.Equal(ids, spec.ids) || len(match.Profile) != 1 || match.Profile[0].Key != spec.key {
			t.Fatalf("personal profile %s: %+v, matches %v", spec.key, match.Profile, ids)
		}
	}
}
