package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
	"github.com/khordestan/anime-intelligence/internal/publicref"
)

// Score the actual Personal Match entry point against a frozen public review
// that remains outside the ranker's inputs. Unjudged titles are not negatives.
func TestFreshPreviewPersonalMatchLevelingContext(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	const digest = "e371528992d8bb682cfa407a59bd62c2662292d5d80b4197053e8a344b615fb5"
	payload, err := os.ReadFile("docs/evidence/personal-match-leveling-context/judgments.json")
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(payload)) != digest {
		t.Fatal("the independently recorded cohort changed")
	}
	var f struct {
		Version, K int
		Works      []struct {
			Provider, ExternalID, FixedID, Title, Format, Context, Source string
			Year                                                          int
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&f); err != nil || decoder.Decode(new(any)) != io.EOF ||
		f.Version != 1 || f.K != 5 || len(f.Works) != 9 {
		t.Fatalf("invalid frozen review fixture: %v", err)
	}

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
	if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	call := func(method, path, token string, input, output any, status int) {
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
		if w.Code != status || output != nil && json.Unmarshal(w.Body.Bytes(), output) != nil {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, status)
		}
	}
	labels := map[string]string{}
	counts := map[string]int{}
	for _, work := range f.Works {
		if !publicref.Valid(work.Source) {
			t.Fatal("missing public review reference")
		}
		id := work.FixedID
		if id == "" {
			id = previewTitleID(work.Provider, work.ExternalID).String()
		}
		if labels[id] != "" || work.Context != "in-game" && work.Context != "outside-game" && work.Context != "unjudged" {
			t.Fatal("duplicate edition or unknown judgment")
		}
		var d store.CatalogDetails
		call("GET", "/anime/"+id+"/details", "", nil, &d, 200)
		if d.Anime.ID != id || d.Anime.Title != work.Title || d.Anime.MediaType != work.Format ||
			d.Anime.ReleaseYear != work.Year || !slices.Contains(d.ExternalIDs, store.CatalogExternalID{Provider: work.Provider, ExternalID: work.ExternalID}) {
			t.Fatalf("the reviewed identity did not resolve exactly: %s", work.Title)
		}
		labels[id] = work.Context
		counts[work.Context]++
	}
	if counts["in-game"] != 3 || counts["outside-game"] != 3 || counts["unjudged"] != 3 {
		t.Fatal("the fixed denominators changed")
	}

	path := "/recommendations?limit=" + strconv.Itoa(f.K)
	call(http.MethodGet, path, "", nil, nil, http.StatusUnauthorized)
	for _, owner := range []struct {
		email, password, feature, context string
	}{{previewEmail, state.keys.First, insideLeveling, "in-game"}, {secondEmail, state.keys.Second, outsideLeveling, "outside-game"}} {
		if err := createSyntheticAccount(ctx, db, owner.email, owner.password); err != nil {
			t.Fatal("could not prepare an isolated synthetic preference")
		}
		session, err := db.Login(ctx, owner.email, owner.password)
		if err != nil {
			t.Fatal("could not sign in as the synthetic owner")
		}
		call("PUT", "/preferences/"+owner.feature, session.Token, map[string]float64{"weight": 1}, nil, 204)
		var first, wide postgres.PersonalMatches
		call("GET", path, session.Token, nil, &first, 200)
		call("GET", "/recommendations?limit=100", session.Token, nil, &wide, 200)
		if len(first.Items) > f.K || len(first.Items) > len(wide.Items) ||
			len(first.Profile) != 1 || first.Profile[0].Key != owner.feature ||
			first.Profile[0].Declared == nil || first.Profile[0].Declared.Weight != 1 ||
			first.Profile[0].Inferred != nil || first.Profile[0].Feedback != nil {
			t.Fatal("the endpoint lost the synthetic taste brief or exceeded its cutoff")
		}
		for i, item := range first.Items {
			if wide.Items[i].AnimeID != item.AnimeID {
				t.Fatal("the wider request changed the first-page prefix")
			}
		}
		firstHits, firstUnjudged, allHits := 0, 0, 0
		seen := map[string]bool{}
		for i, item := range wide.Items {
			if seen[item.AnimeID] || len(item.Evidence) == 0 || item.Evidence[0].FeatureKey != owner.feature {
				t.Fatal("ranked row repeated an edition or lacked the exact reason")
			}
			seen[item.AnimeID] = true
			switch labels[item.AnimeID] {
			case owner.context:
				allHits++
				if i < len(first.Items) {
					firstHits++
				}
			case "", "unjudged":
				if i < len(first.Items) {
					firstUnjudged++
				}
			default:
				t.Errorf("known opposite progression returned for %s: %s", owner.context, item.Title)
			}
		}
		t.Logf("real Personal Match %s at k=%d: %d/%d relevant, %d unjudged; wider %d/%d", owner.context, f.K, firstHits,
			counts[owner.context], firstUnjudged, allHits, counts[owner.context])
		minFirstHits := 2
		if owner.context == "outside-game" {
			minFirstHits = 3
		}
		if firstHits < minFirstHits || allHits != counts[owner.context] {
			t.Errorf("%s: relevant work missing or first-page recall regressed", owner.context)
		}
	}
}
