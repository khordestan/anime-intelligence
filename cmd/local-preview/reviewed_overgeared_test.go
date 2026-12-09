package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestFreshPreviewOvergearedSeparatesActualDaysFromAirPlans(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("set LOCAL_PREVIEW_INTEGRATION=1 with disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx := context.Background()
	dir := t.TempDir()
	state, err := openRehearsal(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	admin, curator, db, stop, err := startDatabase(ctx, dir, cleanEnv(dir, "127.0.0.1:8080"), state)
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
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, body string, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body)))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("catalog request failed: %s %d", path, w.Code)
		}
	}
	id := previewTitleID("offline-preview-reviewed-overgeared", "overgeared-tv-2026").String()
	for _, q := range []string{"Overgeared", "Tempal"} {
		var list struct{ Items []store.Anime }
		call("GET", "/anime?q="+q, "", &list)
		if len(list.Items) != 1 || list.Items[0].ID != id {
			t.Fatalf("both labels should find the exact TV adaptation: %s got %d titles", q, len(list.Items))
		}
	}
	var d store.CatalogDetails
	call("GET", "/anime/"+id+"/details", "", &d)
	if d.Anime.Title != "Overgeared" || d.Anime.MediaType != "TV" || d.Anime.ReleaseYear != 2026 || d.SeasonNumber != 1 ||
		!d.Anime.EpisodeCountKnown || d.Anime.EpisodeCount != 12 || len(d.Episodes) != 0 || len(d.ConfirmedEpisodeDates) != 2 {
		t.Fatalf("wrong Overgeared TV scope: %+v", d)
	}
	for i, day := range []string{"2026-11-29", "2026-12-06"} {
		obs := d.ConfirmedEpisodeDates[i]
		if obs.Number != 10+i || obs.Date != day || !strings.HasPrefix(obs.Reference, "https://www.crunchyroll.com/watch/") {
			t.Fatalf("unexpected retrospective observation: %+v", obs)
		}
	}
	if len(d.CuratedFeatures) != 2 {
		t.Fatalf("wrong level-up evidence: %+v", d.CuratedFeatures)
	}
	for _, key := range []string{"power.leveling_system", "power.leveling_in_game"} {
		if !slices.ContainsFunc(d.CuratedFeatures, func(f store.CuratedCatalogFeature) bool {
			return f.Key == key && f.PublicReference == "https://tempal-anime.net/introduction/"
		}) {
			t.Fatalf("missing exact public leveling citation for %s", key)
		}
	}
	type facts struct {
		Items []struct {
			Evidence []struct {
				ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
				EpisodeFacts          []json.RawMessage
			}
		}
	}
	for _, tc := range []struct{ scope, day string }{
		{`{"episodeNumber":11}`, "2026-12-06"}, {`{"episodeNumber":11,"track":"SUB"}`, ""},
		{`{"episodeNumber":11,"track":"DUB"}`, ""}, {`{"episodeNumber":12}`, ""},
	} {
		var result facts
		call("POST", "/analysis/catalog", `{"topics":["confirmedReleases"],"animeIds":["`+id+`"],"releaseScope":`+tc.scope+`}`, &result)
		if len(result.Items) != 1 || len(result.Items[0].Evidence) != 1 {
			t.Fatalf("wrong resolved title/evidence: %+v", result)
		}
		item := result.Items[0].Evidence[0]
		if len(item.EpisodeFacts) != 0 || (tc.day == "" && len(item.ConfirmedEpisodeDates) != 0) ||
			(tc.day != "" && (len(item.ConfirmedEpisodeDates) != 1 || item.ConfirmedEpisodeDates[0].Date != tc.day)) {
			t.Fatalf("wrong date or assumed availability for %s: %+v", tc.scope, item)
		}
	}
	var list struct{ Items []store.Anime }
	call("GET", "/anime?q=Overgeared&style=In-game+progression", "", &list)
	if len(list.Items) != 1 || list.Items[0].ID != id {
		t.Fatal("Overgeared did not match in-game progression")
	}
	for _, filter := range []string{"style=Leveling+outside+a+game", "confirmedRelease=true"} {
		call("GET", "/anime?q=Overgeared&"+filter, "", &list)
		if len(list.Items) != 0 {
			t.Fatalf("incorrect filter match: %s", filter)
		}
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)+
  (SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("offline release evidence created events: %d %v", effects, err)
	}
}
