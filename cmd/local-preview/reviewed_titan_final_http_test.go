package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewTitanFinalKeepsReviewedEditionsDistinct(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	root := t.TempDir()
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
	if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := createSyntheticAccount(ctx, db, previewEmail, state.keys.First); err != nil {
		t.Fatal(err)
	}
	login, err := db.Login(ctx, previewEmail, state.keys.First)
	if err != nil {
		t.Fatal("could not authenticate the synthetic account")
	}

	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token string, body any, status int, out any) {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal("could not encode fixture request")
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(data))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		h.ServeHTTP(rec, req)
		if rec.Code != status || out != nil && json.Unmarshal(rec.Body.Bytes(), out) != nil {
			t.Fatalf("%s %s: unexpected HTTP status or projection %d", method, path, rec.Code)
		}
	}
	type list struct{ Items []store.Anime }
	// Frozen publisher judgment: 60–75, 76–87, a pair of long original
	// television specials, and a distinct re-edited theatrical work.
	// The sources are documented in docs/evidence/preview-titan-final.
	const provider = "offline-preview-titan-final"
	cases := []struct {
		key, title, query, format, pre, relation string
		year, total                              int
		season, part                             int32
	}{
		{"final-part-1", "Attack on Titan The Final Season Part 1", "Attack on Titan Season 4 Part 1", "TV", "anchor", "PREQUEL", 2020, 16, 4, 1},
		{"final-part-2", "Attack on Titan The Final Season Part 2", "Attack on Titan Season 4 Part 2", "TV", "final-part-1", "PREQUEL", 2022, 12, 4, 2},
		{"final-chapters-specials", "Attack on Titan: The Final Chapters", "The Final Chapters", "SPECIAL", "final-part-2", "PREQUEL", 2023, 2, 4, 0},
		{"last-attack-film", "Attack on Titan: The Last Attack", "The Last Attack", "MOVIE", "final-chapters-specials", "ALTERNATIVE", 2024, 0, 0, 0},
	}
	idFor := func(key string) string {
		if key == "anchor" {
			return previewTitleID("offline-preview-titan", "C440816").String()
		}
		return previewTitleID(provider, key).String()
	}
	for _, tc := range cases {
		var rows list
		query := "/anime?q=" + url.QueryEscape(tc.query) + "&mediaType=" + tc.format
		call("GET", query, "", nil, 200, &rows)
		id := idFor(tc.key)
		if len(rows.Items) != 1 || rows.Items[0].ID != id || rows.Items[0].Title != tc.title {
			t.Fatalf("independent evidence found a missing or ambiguous edition: %s (%d results)", tc.title, len(rows.Items))
		}
		var d store.CatalogDetails
		call("GET", "/anime/"+id+"/details", "", nil, 200, &d)
		a := d.Anime
		if a.MediaType != tc.format || a.ReleaseYear != tc.year || d.SeasonNumber != tc.season ||
			d.PartNumber != tc.part || a.EpisodeCountKnown != (tc.total > 0) || a.EpisodeCount != tc.total ||
			a.Status != "FINISHED" || d.Provider != provider || len(d.Episodes) != 0 ||
			d.PremierePlan != nil || !slices.ContainsFunc(d.Relations, func(r store.CatalogRelation) bool {
			return r.AnimeID == idFor(tc.pre) && r.Type == tc.relation
		}) {
			t.Fatalf("independent evidence disagrees for %s", tc.title)
		}
		var expectedDays []store.CatalogConfirmedEpisodeDate
		if tc.format == "SPECIAL" {
			const source = "https://www.crunchyroll.com/news/announcements/2024/12/20/attack-on-titan-the-last-attack-movie-international-theatrical-release-dates"
			expectedDays = []store.CatalogConfirmedEpisodeDate{
				{Number: 1, Date: "2023-03-04", Reference: source},
				{Number: 2, Date: "2023-11-05", Reference: source},
			}
		}
		if !slices.Equal(d.ConfirmedEpisodeDates, expectedDays) {
			t.Fatalf("the reviewed cut was assigned another edition's date evidence: %s", tc.title)
		}
		if tc.format == "SPECIAL" {
			type answer struct {
				Items []struct {
					Evidence []struct {
						ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
						EpisodeFacts          []json.RawMessage
					}
				}
			}
			for _, scope := range []map[string]any{
				{"episodeNumber": 2}, {"episodeNumber": 2, "track": "DUB"}, {"episodeNumber": 94},
			} {
				var a answer
				call("POST", "/analysis/catalog", "", map[string]any{
					"animeIds": []string{id}, "topics": []string{"confirmedReleases"}, "releaseScope": scope,
				}, 200, &a)
				var want []store.CatalogConfirmedEpisodeDate
				if scope["episodeNumber"] == 2 && scope["track"] == nil {
					want = expectedDays[1:]
				}
				if len(a.Items) != 1 || len(a.Items[0].Evidence) != 1 ||
					len(a.Items[0].Evidence[0].EpisodeFacts) != 0 || !slices.Equal(a.Items[0].Evidence[0].ConfirmedEpisodeDates, want) {
					t.Fatal("special broadcast evidence crossed episode, track, or cut")
				}
			}
		}

		query += "&confirmedRelease=true"
		call("GET", query, "", nil, 200, &rows)
		if len(rows.Items) != 0 {
			t.Fatal("an installment identity implied confirmed availability")
		}

		var e store.Entry
		if tc.format == "MOVIE" {
			call("POST", "/tracker", login.Token, map[string]any{"animeId": id, "watchStatus": "WATCHING", "episodesWatched": 0}, 201, &e)
			if e.EpisodesWatched != 0 || e.MediaType != "MOVIE" || e.TotalEpisodes != 0 {
				t.Fatal("the film acquired an episode count from its alternate cut")
			}
			call("PATCH", "/tracker/"+e.ID, login.Token, map[string]string{"watchStatus": "COMPLETED"}, 200, &e)
			if e.WatchStatus != "COMPLETED" || e.EpisodesWatched != 0 {
				t.Fatal("the theatrical alternative must support status-only tracking")
			}
		} else {
			call("POST", "/tracker", login.Token, map[string]any{"animeId": id, "watchStatus": "WATCHING", "episodesWatched": 1}, 201, &e)
			if e.TotalEpisodes != tc.total || e.EpisodesWatched != 1 || e.AnimeID != id {
				t.Fatal("the entry used a different edition's total")
			}
		}
	}
	var tvOnly list
	call("GET", "/anime?q=Attack%20on%20Titan&seasonNumber=4&partNumber=2", "", nil, 200, &tvOnly)
	if len(tvOnly.Items) != 1 || tvOnly.Items[0].ID != idFor("final-part-2") {
		t.Fatal("the specials or film were misidentified as the second TV part")
	}
	var graph struct{ Nodes []struct{ ID string } }
	call("GET", "/anime/"+idFor("final-chapters-specials")+"/continuity", "", nil, 200, &graph)
	if !slices.ContainsFunc(graph.Nodes, func(n struct{ ID string }) bool { return n.ID == idFor("final-part-2") }) ||
		slices.ContainsFunc(graph.Nodes, func(n struct{ ID string }) bool { return n.ID == idFor("last-attack-film") }) {
		t.Fatal("the theatrical edit was treated as a franchise sequel")
	}
}
