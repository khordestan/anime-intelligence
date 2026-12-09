package postgres_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

func TestReviewedSeasonOneAcademyAndDungeon(t *testing.T) {
	db, owner, _, runtimeDSN := testDB(t)
	ctx := context.Background()
	const dir = "../../../docs/evidence/academy-dungeon/"
	now := time.Now().UTC()
	read := func(path string) []byte {
		t.Helper()
		value, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	down := string(read("../../../migrations/000076_setting_styles.down.sql"))
	up := string(read("../../../migrations/000076_setting_styles.up.sql"))
	assertTaxonomy := func(want int) {
		t.Helper()
		var count int
		err := owner.QueryRow(ctx, `SELECT count(*) FROM anime_features
			WHERE feature_key IN ('world.magic_academy','world.dungeon_exploration')
				AND category='SETTING' AND active AND NOT spoiler_sensitive`).Scan(&count)
		if err != nil || count != want {
			t.Fatalf("setting taxonomy: %d want %d %v", count, want, err)
		}
	}
	assertTaxonomy(2)
	queueExec(t, owner, down)
	assertTaxonomy(0)
	queueExec(t, owner, up)
	assertTaxonomy(2)

	catalog, err := feed.Decode(bytes.NewReader(read(dir+"catalog.json")), now)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := curation.Decode(bytes.NewReader(read(dir+"features.json")), now)
	if err != nil {
		t.Fatal(err)
	}

	const academy = "world.magic_academy"
	const dungeon = "world.dungeon_exploration"
	cases := []struct {
		external string
		features []string
	}{
		{"wistoria-s1", []string{dungeon, academy}},
		{"mashle-s1", []string{academy}},
		{"little-witch-tv", []string{academy}},
		{"danmachi-s1", []string{dungeon}},
		{"delicious-s1", []string{dungeon}},
	}
	if len(catalog.Titles) != len(cases) || len(snapshot.Records) != 6 {
		t.Fatalf("unexpected fixture dimensions: %d titles, %d reviews", len(catalog.Titles), len(snapshot.Records))
	}
	queueExec(t, owner, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Offline setting acceptance',true,'https://example.test/fixture')`, catalog.Provider)
	var ids []string
	for i, c := range cases {
		title := catalog.Titles[i]
		if title.ExternalID != c.external || title.SeasonNumber != 1 {
			t.Fatalf("scope: %+v", title)
		}
		id := fmt.Sprintf("33100000-0000-4000-8000-%012d", i+1)
		ids = append(ids, id)
		queueExec(t, owner, "INSERT INTO anime(id,canonical_title) VALUES($1,$2)", id, title.Title)
		queueExec(t, owner, "INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)", id, catalog.Provider, c.external)
	}
	if _, err := catalogsync.Import(ctx, owner, catalog, now); err != nil {
		t.Fatal(err)
	}

	u, err := url.Parse(runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	name := u.User.Username() + "_setting_curator"
	role := pgx.Identifier{name}.Sanitize()
	queueExec(t, owner, strings.ReplaceAll(string(read("../../../deployments/curator-role.sql")), "anime_curator", role))
	t.Cleanup(func() { _, _ = owner.Exec(ctx, "DROP OWNED BY "+role); _, _ = owner.Exec(ctx, "DROP ROLE "+role) })
	pass, _ := u.User.Password()
	queueExec(t, owner, "ALTER ROLE "+role+" PASSWORD '"+pass+"'")
	u.User = url.UserPassword(name, pass)
	curator, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer curator.Close(ctx)
	if err := catalogsync.CheckWriter(ctx, curator); err != nil {
		t.Fatal(err)
	}

	handler := httpapi.NewPostgresRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db)
	get := func(path string, dest any) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil))
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), dest) != nil {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		for _, record := range snapshot.Records {
			if strings.Contains(w.Body.String(), record.Reference) {
				t.Fatalf("raw review link exposed for %s", path)
			}
		}
	}
	filter := func(label string, want []string) {
		t.Helper()
		var page struct{ Items []store.Anime }
		get("/anime?style="+url.QueryEscape(label), &page)
		var got []string
		for _, item := range page.Items {
			got = append(got, item.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("%s got %v want %v", label, got, want)
		}
	}
	filter("Magic academy", nil)
	filter("Dungeon exploration", nil)
	if got, err := curation.Apply(ctx, curator, snapshot, now); err != nil || got.Inserted != 6 {
		t.Fatalf("curator import: %+v %v", got, err)
	}
	if got, err := curation.Apply(ctx, curator, snapshot, now); err != nil || got.Inserted != 0 || got.Unchanged != 6 {
		t.Fatalf("curator replay: %+v %v", got, err)
	}
	// The rollback must not silently erase an observation or mark it inactive.
	if _, err := owner.Exec(ctx, down); err == nil {
		t.Fatal("rollback removed labels with retained evidence")
	} else {
		var violation *pgconn.PgError
		if !errors.As(err, &violation) || violation.Code != "23503" {
			t.Fatalf("unexpected rollback error: %v", err)
		}
	}
	assertTaxonomy(2)
	filter("Magic academy", []string{ids[0], ids[1], ids[2]})
	filter("Dungeon exploration", []string{ids[0], ids[3], ids[4]})
	filter("Leveling system", nil)
	for i, c := range cases {
		var details store.CatalogDetails
		get("/anime/"+ids[i]+"/details", &details)
		var got []string
		for _, f := range details.CuratedFeatures {
			got = append(got, f.Key)
		}
		slices.Sort(got)
		if details.Anime.ID != ids[i] || details.Anime.Title != catalog.Titles[i].Title || details.SeasonNumber != 1 ||
			!slices.Equal(got, c.features) || len(details.Genres) != 0 || len(details.Episodes) != 0 {
			t.Fatalf("wrong scope or extra evidence for %s: %+v", c.external, details)
		}
	}
}
