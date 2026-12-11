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
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewReviewedCodeGeass(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, root, now := context.Background(), t.TempDir(), time.Now().UTC()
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
	// A missing reviewed TV mapping must leave neither a partial pack nor a source.
	if seedReviewedCodeGeass(ctx, admin, now) == nil {
		t.Fatal("packed editions were allowed without a verified television anchor")
	}
	var providerCount int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM data_sources WHERE provider_key=$1", codeGeassPreviewProvider).Scan(&providerCount); err != nil || providerCount != 0 {
		t.Fatal("an unverified anchor left a partial source")
	}
	if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	if err := seedReviewedCodeGeass(ctx, admin, now.Add(time.Minute)); err != nil {
		t.Fatal("exact independent source replay failed")
	}
	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token string, input, output any, status int) {
		t.Helper()
		value, err := json.Marshal(input)
		if err != nil {
			t.Fatal("could not encode fixture")
		}
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(value))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status || output != nil && json.Unmarshal(w.Body.Bytes(), output) != nil {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, status)
		}
	}

	tv := previewTitleID(reviewedTVProvider, "C12499").String()
	r2 := previewTitleID(classicBatchProvider, "code-geass-r2").String()
	id := func(key string) string { return previewTitleID(codeGeassPreviewProvider, key).String() }
	filmChain := []string{id("initiation"), id("transgression"), id("glorification"), id("resurrection")}
	actChain := []string{id("roze-act-1"), id("roze-act-2"), id("roze-act-3"), id("roze-act-4")}
	online := id("roze-online")
	has := func(d store.CatalogDetails, target, kind string) bool {
		return slices.ContainsFunc(d.Relations, func(r store.CatalogRelation) bool { return r.AnimeID == target && r.Type == kind })
	}
	for _, row := range []struct {
		id, media, link, kind string
		year, count           int
	}{
		{tv, "TV", filmChain[0], "ALTERNATIVE", 2006, 25},
		{r2, "TV", tv, "PREQUEL", 2008, 25},
		{filmChain[0], "MOVIE", tv, "ALTERNATIVE", 2017, 0},
		{filmChain[1], "MOVIE", filmChain[0], "PREQUEL", 2018, 0},
		{filmChain[2], "MOVIE", filmChain[1], "PREQUEL", 2018, 0},
		{filmChain[3], "MOVIE", filmChain[2], "PREQUEL", 2019, 0},
		{actChain[0], "MOVIE", "", "", 2024, 0},
		{actChain[1], "MOVIE", actChain[0], "PREQUEL", 2024, 0},
		{actChain[2], "MOVIE", actChain[1], "PREQUEL", 2024, 0},
		{actChain[3], "MOVIE", actChain[2], "PREQUEL", 2024, 0},
		{online, "ONA", actChain[0], "ALTERNATIVE", 2024, 12},
	} {
		var d store.CatalogDetails
		call("GET", "/anime/"+row.id+"/details", "", nil, &d, 200)
		if d.Anime.ID != row.id || d.Anime.MediaType != row.media || d.Anime.ReleaseYear != row.year ||
			d.Anime.EpisodeCountKnown != (row.count > 0) || d.Anime.EpisodeCount != row.count ||
			d.SeasonNumber != 0 || d.PartNumber != 0 || (row.link != "" && !has(d, row.link, row.kind)) {
			t.Errorf("incorrect exact edition or public relation for %s: %+v", row.id, d.Anime)
		}
		if row.media != "TV" && (d.Provider != codeGeassPreviewProvider || d.PremierePlan != nil ||
			len(d.Episodes)+len(d.ConfirmedEpisodeDates) != 0 || d.Anime.Status != "FINISHED") {
			t.Errorf("new edition has incorrect evidence scope: %s", row.id)
		}
	}

	for _, scope := range []struct {
		query string
		want  []string
	}{
		{"q=Code+Geass&mediaType=TV", []string{tv, r2}},
		{"q=Code+Geass&mediaType=MOVIE", append(slices.Clone(filmChain), actChain...)},
		{"q=Roze+of+the+Recapture&mediaType=ONA", []string{online}},
	} {
		var result struct{ Items []store.Anime }
		call("GET", "/anime?limit=100&cursor=start&"+scope.query, "", nil, &result, 200)
		got := make([]string, 0, len(result.Items))
		for _, a := range result.Items {
			got = append(got, a.ID)
		}
		slices.Sort(got)
		slices.Sort(scope.want)
		if !slices.Equal(got, scope.want) {
			t.Errorf("catalog search %s returned the wrong editions: %v", scope.query, got)
		}
	}

	for _, chain := range [][]string{{tv, r2}, filmChain, actChain, {online}} {
		var c store.Continuity
		call("GET", "/anime/"+chain[0]+"/continuity", "", nil, &c, 200)
		if c.RootID != chain[0] || len(c.Nodes) != len(chain) || len(c.Edges) != len(chain)-1 {
			t.Fatalf("unexpected continuity across adaptation branches: root %s nodes %d edges %d", c.RootID, len(c.Nodes), len(c.Edges))
		}
		for _, k := range chain {
			if !slices.ContainsFunc(c.Nodes, func(n store.ContinuityNode) bool { return n.ID == k }) {
				t.Fatalf("continuity is missing a scoped edition: %s", k)
			}
		}
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal("could not create disposable account")
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal("could not sign in with disposable account")
	}
	for _, tc := range []struct {
		id    string
		count int
	}{
		{r2, 25}, {online, 6}, {actChain[0], 0},
	} {
		call("POST", "/tracker", login.Token, map[string]any{
			"animeId": tc.id, "watchStatus": "WATCHING", "episodesWatched": tc.count,
		}, nil, 201)
	}
	var library struct{ Items []store.Entry }
	call("GET", "/tracker", login.Token, nil, &library, 200)
	if len(library.Items) != 3 {
		t.Fatal("distinct cuts did not retain separate progress entries")
	}
	for i, k := range []string{r2, online, actChain[0]} {
		if !slices.ContainsFunc(library.Items, func(e store.Entry) bool {
			return e.AnimeID == k && e.EpisodesWatched == []int{25, 6, 0}[i] && e.TotalEpisodes == []int{25, 12, 0}[i]
		}) {
			t.Errorf("progress or totals crossed distinct editions: %s", k)
		}
	}
	var work int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
		+ (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
		+ (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&work); err != nil || work != 0 {
		t.Fatal("the metadata-only catalog created schedule, notification or provider work")
	}
}
