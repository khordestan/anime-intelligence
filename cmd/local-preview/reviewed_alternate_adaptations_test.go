package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewSeparatesAlternateAdaptations(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, root := context.Background(), t.TempDir()
	state, err := openRehearsal(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, root, cleanEnv(root, "127.0.0.1:8080"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer admin.Close(ctx)
	defer curator.Close(ctx)
	defer db.Close()
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token string, input, out any, status int) {
		t.Helper()
		value, err := json.Marshal(input)
		if err != nil {
			t.Fatal("could not encode fixture")
		}
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(value))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status || (out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil) {
			t.Fatalf("%s %s: unexpected response status %d (want %d)", method, path, w.Code, status)
		}
	}
	type edition struct {
		name, key   string
		year, total int
	}
	const provider = "offline-preview-reviewed-alternate-adaptations"
	hunter := [2]edition{{"Hunter × Hunter (1999)", "hunter-1999", 1999, 62}, {"Hunter x Hunter (2011)", "hunter-2011", 2011, 148}}
	fma := [2]edition{{"Fullmetal Alchemist (2003)", "fullmetal-2003", 2003, 51}, {"Fullmetal Alchemist: Brotherhood", "fullmetal-2009", 2009, 64}}
	id := func(e edition) string {
		switch e.key {
		case "hunter-2011":
			return "10000000-0000-4000-8000-000000000005"
		case "fullmetal-2009":
			return "10000000-0000-4000-8000-000000000004"
		default:
			return previewTitleID(provider, e.key).String()
		}
	}
	for _, family := range []struct {
		query string
		pair  [2]edition
	}{{"Hunter+x+Hunter", hunter}, {"Fullmetal+Alchemist", fma}} {
		var results struct{ Items []store.Anime }
		call("GET", "/anime?mediaType=TV&q="+family.query, "", nil, &results, 200)
		if len(results.Items) != 2 {
			t.Fatalf("edition search %s: got %d titles, want two adaptations", family.query, len(results.Items))
		}
		for i, e := range family.pair {
			other := family.pair[1-i]
			if !slices.ContainsFunc(results.Items, func(a store.Anime) bool { return a.ID == id(e) && a.Title == e.name }) {
				t.Fatal("search lost the selected stable edition ID")
			}
			var d store.CatalogDetails
			call("GET", "/anime/"+id(e)+"/details", "", nil, &d, 200)
			wantProvider := provider
			if i == 1 {
				wantProvider = ""
			}
			if d.Provider != wantProvider || d.Anime.ID != id(e) || d.Anime.Status != "FINISHED" ||
				d.Anime.ReleaseYear != e.year || !d.Anime.EpisodeCountKnown || d.Anime.EpisodeCount != e.total ||
				d.SeasonNumber != 0 || d.PartNumber != 0 || d.PremierePlan != nil || len(d.Episodes)+len(d.ConfirmedEpisodeDates) != 0 ||
				len(d.Relations) != 1 || d.Relations[0].Type != "ALTERNATIVE" || d.Relations[0].AnimeID != id(other) {
				t.Fatalf("metadata or alternative relationship mixed editions: %s", e.name)
			}
			var chain store.Continuity
			call("GET", "/anime/"+id(e)+"/continuity", "", nil, &chain, 200)
			if chain.RootID != id(e) || len(chain.Nodes) != 1 || len(chain.Edges) != 0 {
				t.Fatalf("alternative got linked as a sequel: %s", e.name)
			}
		}
	}
	// The fictional release below never attaches an invented date to a real work.
	synthetic := func(at time.Time, release bool) feed.Snapshot {
		s := previewRelease(at, release)
		s.Provider = "offline-preview-test-alternative"
		for i := range s.Titles {
			v := &s.Titles[i]
			v.Title = "Fictional alternate adaptation " + v.ExternalID
			v.SeasonNumber = 0
			if v.ExternalID == "two" {
				v.Relations[0].Type = "ALTERNATIVE"
			}
		}
		return s
	}
	if err := seedNewPreviewSnapshot(ctx, admin, synthetic(now, false), now, "Test-only fictional adaptations", "https://example.test/alternative", 0); err != nil {
		t.Fatal("could not prepare isolated fictional alternatives")
	}
	fixtureID := func(key string) string { return previewTitleID("offline-preview-test-alternative", key).String() }
	tokens := make([]string, 2)
	for i, email := range []string{previewEmail, secondEmail} {
		password := []string{state.keys.First, state.keys.Second}[i]
		if err := createSyntheticAccount(ctx, db, email, password); err != nil {
			t.Fatal("could not prepare synthetic verified account")
		}
		session, err := db.Login(ctx, email, password)
		if err != nil {
			t.Fatal("could not sign in as synthetic account")
		}
		tokens[i] = session.Token
		call("POST", "/tracker", tokens[i], map[string]any{"animeId": id(hunter[i]), "watchStatus": "WATCHING", "episodesWatched": 2 + i}, nil, 201)
		call("PUT", "/follows/"+id(hunter[i]), tokens[i], map[string]string{"scope": "FRANCHISE", "track": "SUB"}, nil, 204)
		call("GET", "/follows/"+id(hunter[1-i]), tokens[i], nil, nil, 404)
		var library struct{ Items []store.Entry }
		call("GET", "/tracker", tokens[i], nil, &library, 200)
		if len(library.Items) != 1 || library.Items[0].AnimeID != id(hunter[i]) ||
			library.Items[0].EpisodesWatched != 2+i || library.Items[0].TotalEpisodes != hunter[i].total {
			t.Fatal("another alternative changed the owner's saved progress or total")
		}
		call("PUT", "/follows/"+fixtureID([]string{"one", "two"}[i]), tokens[i], map[string]string{"scope": "FRANCHISE", "track": "SUB"}, nil, 204)
	}
	releaseAt := time.Now().UTC().Truncate(time.Microsecond)
	imported, err := catalogsync.Import(ctx, admin, synthetic(releaseAt, true), releaseAt)
	if err != nil || imported.ReleaseEvents != 1 {
		t.Fatal("expected one test-only fictional release")
	}
	for i, token := range tokens {
		var notices struct{ Items []postgres.Notification }
		call("GET", "/notifications", token, nil, &notices, 200)
		if (i == 0 && len(notices.Items) != 0) || (i == 1 && (len(notices.Items) != 1 || notices.Items[0].AnimeID != fixtureID("two"))) {
			t.Fatal("fictional release reached an unrelated adaptation or not its exact follower")
		}
	}
	t.Log("separate adaptations: Hunter × Hunter 62/148, Fullmetal Alchemist 51/64, isolated progress and fictional alternative alerts")
}
