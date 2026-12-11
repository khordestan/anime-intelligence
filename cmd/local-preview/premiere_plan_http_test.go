package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
)

func TestFreshPreviewPremierePlansAreNotEpisodeEvidence(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, dir := context.Background(), t.TempDir()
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
	call := func(method, path string, body any, into any) {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(data)))
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), into) != nil {
			t.Fatalf("HTTP %s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	type plan struct{ Period, Reference string }
	type fact struct {
		Field                               string
		PremierePlan                        *plan
		EpisodeFacts, ConfirmedEpisodeDates []json.RawMessage
	}
	for _, c := range []struct {
		provider, key, period, reference, question string
	}{
		{frierenPreviewProvider, "frieren-s3", "2027-10", "https://frieren-anime.jp/news/5417/", "فصل سوم فریرن کی شروع می‌شه؟"},
		{progressionContinuationsProvider, "shangri-la-frontier-s3", "2027-01-10", "https://anime.shangrilafrontier.com/onair/", "When will the third season of Shangri-La Frontier premiere?"},
		{doroProvider, "season-3", "", "", "When does Dorohedoro Season 3 come out?"},
		{numberedSeasonsProvider, "mashle-s3", "2027-01", mashleSeasonNews, "When will the third season of Mashle premiere?"},
		{dandadanPreviewProvider, "season-3", "2027", dandadanPremiereSource, "فصل سوم داندادان کی پخش می‌شه؟"},
		{eminencePreviewProvider, "lost-echoes", "2027-05", lostEchoesPremiereSource, "When will The Eminence in Shadow: Lost Echoes premiere?"},
		{kaijuTheatricalProvider, "final-chapter", "2027", kaijuFilmPlanSource, "When will Kaiju No. 8 Final Chapter premiere?"},
		{soloTheatricalProvider, "beyond-the-system", "", "", "When will Solo Leveling: Beyond the System premiere?"},
	} {
		id := previewTitleID(c.provider, c.key).String()
		var d struct {
			PremierePlan *plan
			Anime        struct {
				Status            string
				EpisodeCountKnown bool
			}
			Episodes, ConfirmedEpisodeDates []json.RawMessage
		}
		call("GET", "/anime/"+id+"/details", nil, &d)
		if d.Anime.Status != "ANNOUNCED" || d.Anime.EpisodeCountKnown || len(d.Episodes) != 0 || len(d.ConfirmedEpisodeDates) != 0 {
			t.Fatalf("%s: wrong status, total, or release facts", c.key)
		}
		want := plan{c.period, c.reference}
		if c.period != "" && (d.PremierePlan == nil || *d.PremierePlan != want) || c.period == "" && d.PremierePlan != nil {
			t.Fatalf("%s: details did not preserve the exact source period: %+v", c.key, d.PremierePlan)
		}
		for _, body := range []map[string]any{
			{"question": c.question, "animeIds": []string{id}},
			{"topics": []string{"upcomingSchedule"}, "animeIds": []string{id}, "releaseScope": map[string]any{"episodeNumber": 1}},
			{"topics": []string{"upcomingSchedule"}, "animeIds": []string{id}, "releaseScope": map[string]any{"track": "DUB"}},
			{"topics": []string{"confirmedReleases"}, "animeIds": []string{id}},
		} {
			var a struct{ Items []struct{ Evidence []fact } }
			call("POST", "/analysis/catalog", body, &a)
			if len(a.Items) != 1 || len(a.Items[0].Evidence) != 1 {
				t.Fatalf("%s: question or explicit scope did not return one evidence topic: %+v", c.key, a)
			}
			f := a.Items[0].Evidence[0]
			currentCivil := time.Now().UTC().Format(time.DateOnly)
			expectPlan := body["question"] != nil && c.period != "" && c.period >= currentCivil[:len(c.period)]
			if (expectPlan && (f.PremierePlan == nil || *f.PremierePlan != want)) || (!expectPlan && f.PremierePlan != nil) ||
				len(f.EpisodeFacts) != 0 || len(f.ConfirmedEpisodeDates) != 0 {
				t.Fatalf("%s: plan was lost or confused with release evidence: %+v", c.key, f)
			}
			if body["question"] != nil && f.Field != "upcomingSchedule" {
				t.Fatalf("%s: natural question selected %s", c.key, f.Field)
			}
		}
	}
	var effects int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule)+(SELECT count(*) FROM domain_events)
        +(SELECT count(*) FROM notifications)+(SELECT count(*) FROM release_email_jobs)`).Scan(&effects); err != nil || effects != 0 {
		t.Fatalf("plan created a schedule or alert: %d %v", effects, err)
	}
}

func TestRetainedPacksWithoutTypedPlansStillVerifyWithoutWrites(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, dir := context.Background(), t.TempDir()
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
	now := time.Now().UTC().Truncate(time.Microsecond)
	old := now.Add(-time.Hour)
	if err := seedPreviewProgression(ctx, admin, curator, old); err != nil {
		t.Fatal(err)
	}
	if ok, err := importProgressionContinuations(ctx, admin, priorFreshContinuationSnapshot(old), 2, old); !ok || err != nil {
		t.Fatalf("old fresh progression pack: %t %v", ok, err)
	}
	if err := seedNewPreviewSnapshot(ctx, admin, frierenOriginalSnapshot(old), old, frierenPreviewName, frierenPreviewReview, 15); err != nil {
		t.Fatal(err)
	}
	if ok, err := addProgressionContinuations(ctx, admin, now); ok || err != nil {
		t.Fatalf("complete earlier progression pack should be read-only: %t %v", ok, err)
	}
	if got, err := addPreviewBroadcastCatalog(ctx, admin, now); got != 2 || err != nil {
		t.Fatalf("only the missing Black Clover pack should be added: %d %v", got, err)
	}
	if got, err := addPreviewBroadcastCatalog(ctx, admin, now.Add(time.Second)); got != 0 || err != nil {
		t.Fatalf("the earlier Frieren pack should still be accepted: %d %v", got, err)
	}
	for provider, key := range map[string]string{frierenPreviewProvider: "frieren-s3", progressionContinuationsProvider: "shangri-la-frontier-s3"} {
		var observed time.Time
		var inserted bool
		err := admin.QueryRow(ctx, `SELECT s.observed_at, m.payload ? 'premierePlan'
			FROM data_sources d JOIN catalog_sync_state s ON s.source_id=d.id
			JOIN anime_external_ids i ON i.provider=d.provider_key
			JOIN catalog_metadata m ON m.source_id=d.id AND m.anime_id=i.anime_id
			WHERE d.provider_key=$1 AND i.external_id=$2`, provider, key).Scan(&observed, &inserted)
		if err != nil || !observed.Equal(old) || inserted {
			t.Fatalf("the previous %s source was rewritten: %s %t %v", provider, observed, inserted, err)
		}
	}
}
