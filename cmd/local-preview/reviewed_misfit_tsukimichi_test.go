package main

import (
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

func TestFreshPreviewReviewedMisfitTsukimichi(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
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
	now := time.Now().UTC()
	if err := seedPreviewCatalog(ctx, admin, curator, now); err != nil {
		t.Fatal(err)
	}
	r := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path string, value any) {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/anime"+path, nil))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), value) != nil {
			t.Fatalf("GET %s failed: %d", path, w.Code)
		}
	}
	type edition struct {
		id, title, external string
		year, total         int
		season, part        int32
	}
	for _, family := range []struct {
		query, provider string
		titles          []edition
	}{
		{"Misfit+of+Demon+King+Academy", misfitPreviewProvider, []edition{
			{"944b285f-3999-8472-9184-38c3ef82ca59", "The Misfit of Demon King Academy", "season-1", 2020, 13, 1, 0},
			{"a351857f-3d59-8330-aac5-95cafd5786f1", "The Misfit of Demon King Academy Season 2 Part 1", "season-2-part-1", 2023, 12, 2, 1},
			{"d9af5ec2-6a06-8843-a656-726487347f87", "The Misfit of Demon King Academy Season 2 Part 2", "season-2-part-2", 2024, 12, 2, 2},
		}},
		{"Tsukimichi", tsukimichiPreviewProvider, []edition{
			{"9ed0eb67-d4ad-81e6-9883-5c9428c4963c", "Tsukimichi: Moonlit Fantasy", "season-1", 2021, 12, 1, 0},
			{"d444cd56-314f-8f10-a39e-06e82ad946bd", "Tsukimichi: Moonlit Fantasy Season 2", "season-2", 2024, 25, 2, 0},
			{"cab4766c-cc74-810d-b104-a92107a09efe", "Tsukimichi: Moonlit Fantasy Season 3", "season-3", 0, 0, 3, 0},
		}},
	} {
		var rows struct{ Items []store.Anime }
		get("?q="+family.query+"&mediaType=TV", &rows)
		if len(rows.Items) != 3 {
			t.Fatalf("unexpected search count for %s: %d", family.query, len(rows.Items))
		}
		var graph store.Continuity
		get("/"+family.titles[0].id+"/continuity", &graph)
		if graph.RootID != family.titles[0].id || len(graph.Nodes) != 3 || len(graph.Edges) != 2 || graph.Truncated {
			t.Fatalf("unexpected continuity for %s", family.query)
		}
		for i, want := range family.titles {
			if !slices.ContainsFunc(rows.Items, func(a store.Anime) bool { return a.ID == want.id }) {
				t.Fatalf("search lost %s", want.title)
			}
			var got store.CatalogDetails
			get("/"+want.id+"/details", &got)
			status := "FINISHED"
			if want.total == 0 {
				status = "ANNOUNCED"
			}
			if got.Anime.ID != want.id || got.Anime.Title != want.title || got.Provider != family.provider ||
				got.Anime.Status != status || got.Anime.MediaType != "TV" || got.Anime.ReleaseYear != want.year ||
				got.Anime.EpisodeCountKnown != (want.total > 0) || got.Anime.EpisodeCount != want.total ||
				got.SeasonNumber != want.season || got.PartNumber != want.part || len(got.ConfirmedEpisodeDates)+len(got.Episodes) > 0 ||
				got.PremierePlan != nil || len(got.ExternalIDs) != 1 || got.ExternalIDs[0].Provider != family.provider ||
				got.ExternalIDs[0].ExternalID != want.external {
				t.Fatalf("incorrect edition tuple for %s: %+v", want.title, got)
			}
			if i > 0 && !slices.ContainsFunc(graph.Edges, func(e store.ContinuityEdge) bool {
				return e.FromID == family.titles[i-1].id && e.ToID == want.id && slices.Equal(e.Providers, []string{family.provider})
			}) {
				t.Fatalf("unexpected predecessor for %s", want.title)
			}
		}
	}
	if added, err := refreshPreviewCatalog(ctx, admin, now.Add(time.Second)); err != nil || added != 0 {
		t.Fatalf("refresh must accept the completed fresh catalog without rewriting it: %d %v", added, err)
	}
	var outbound int
	err = admin.QueryRow(ctx, `SELECT
	  (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	  + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	  + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&outbound)
	if err != nil || outbound != 0 {
		t.Fatal("catalog additions created release or provider work")
	}
}
