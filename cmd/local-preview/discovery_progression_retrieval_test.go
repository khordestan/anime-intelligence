package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
	"github.com/khordestan/anime-intelligence/internal/publicref"
)

// Score the actual first page against edition-specific public judgments.
// A relevant title with no imported style remains in the denominator.
func TestFreshPreviewDiscoveryProgressionRetrieval(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	f, err := os.Open("docs/evidence/progression-continuation-retrieval/judgments.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var fixture struct {
		Version, K int
		Works      []struct{ Key, Provider, ExternalID, Title, Source, FixedID string }
		Intents    []struct {
			Feature                        string
			Relevant, NearMisses, Withhold []string
		}
	}
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fixture); err != nil || decoder.Decode(new(any)) != io.EOF ||
		fixture.Version != 1 || fixture.K != 5 || len(fixture.Works) != 8 || len(fixture.Intents) != 2 {
		t.Fatalf("bad frozen Discovery judgments: %v", err)
	}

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
		t.Fatal("could not authenticate the synthetic owner")
	}
	h := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	get := func(path, token string, status int, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		q := httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil)
		if token != "" {
			q.Header.Set("Authorization", "Bearer "+token)
		}
		h.ServeHTTP(w, q)
		if w.Code != status || out != nil && json.Unmarshal(w.Body.Bytes(), out) != nil {
			t.Fatalf("unexpected Discovery response: %s (%d)", path, w.Code)
		}
	}
	byKey := make(map[string]string, 8)
	byID := make(map[string]string, 8)
	for _, e := range fixture.Works {
		if e.Key == "" || byKey[e.Key] != "" || !publicref.Valid(e.Source) {
			t.Fatal("duplicate case or missing public source")
		}
		id := e.FixedID
		if id == "" {
			id = previewTitleID(e.Provider, e.ExternalID).String()
		}
		if byID[id] != "" {
			t.Fatal("multiple sample labels resolve to the same edition")
		}
		var d store.CatalogDetails
		get("/anime/"+id+"/details", "", http.StatusOK, &d)
		if d.Anime.ID != id || d.Anime.Title != e.Title {
			t.Fatalf("wrong reviewed edition for %s", e.Key)
		}
		exact := false
		for _, x := range d.ExternalIDs {
			if x.Provider == e.Provider && x.ExternalID == e.ExternalID {
				exact = true
			}
		}
		if !exact {
			t.Fatalf("unverified mapping for %s", e.Key)
		}
		byKey[e.Key], byID[id] = id, e.Key
	}
	for _, intent := range fixture.Intents {
		t.Run(intent.Feature, func(t *testing.T) {
			if intent.Feature != insideLeveling && intent.Feature != outsideLeveling {
				t.Fatal("out-of-scope intent")
			}
			judged := map[string]string{}
			for i, rows := range [][]string{intent.Relevant, intent.NearMisses, intent.Withhold} {
				label := []string{"relevant", "near miss", "withheld"}[i]
				for _, key := range rows {
					if byKey[key] == "" || judged[key] != "" {
						t.Fatal("unknown or repeated judgment")
					}
					judged[key] = label
				}
			}
			if len(judged) != len(byKey) || len(intent.Relevant) != 3 || len(intent.NearMisses) != 3 || len(intent.Withhold) != 2 {
				t.Fatal("judgment denominator changed")
			}
			path := "/recommendations/discovery?limit=" + strconv.Itoa(fixture.K) + "&featureKey=" + intent.Feature
			get(path, "", http.StatusUnauthorized, nil)
			seen := map[string]bool{}
			firstHits, firstUnjudged, allHits := 0, 0, 0
			current := path
			for i := 0; ; i++ {
				if i >= 20 {
					t.Fatal("Discovery exceeded the bounded preview catalog")
				}
				var page postgres.DiscoveryPage
				get(current, login.Token, http.StatusOK, &page)
				if len(page.Items) > fixture.K {
					t.Fatal("Discovery exceeded its result cap")
				}
				for _, row := range page.Items {
					if seen[row.AnimeID] {
						t.Fatal("a ranked result repeated an exact edition")
					}
					seen[row.AnimeID] = true
					switch judged[byID[row.AnimeID]] {
					case "relevant":
						allHits++
						if i == 0 {
							firstHits++
						}
					case "near miss", "withheld":
						t.Errorf("unsupported opposite or uncertain style returned: %s", byID[row.AnimeID])
					default:
						if i == 0 {
							firstUnjudged++
						}
					}
				}
				if page.NextCursor == nil {
					break
				}
				next := page.NextCursor
				if next.FeatureKey != intent.Feature {
					t.Fatal("cursor lost the exact feature")
				}
				current = path + "&after=" + next.AnimeID + "&afterCount=" + strconv.Itoa(next.EvidenceCount) + "&afterFeature=" + next.FeatureKey
			}
			t.Logf("real Discovery at k=%d: %d/%d relevant, %d unjudged results; across pages %d/%d relevant",
				fixture.K, firstHits, len(intent.Relevant), firstUnjudged, allHits, len(intent.Relevant))
			// Guard the measured first-page floor without pretending a
			// complete result set proves a complete top-five presentation.
			minFirstHits := 2
			if intent.Feature == outsideLeveling {
				minFirstHits = 3
			}
			if firstHits < minFirstHits {
				t.Errorf("first-page recall fell below the reviewed floor of %d relevant editions", minFirstHits)
			}
			for _, key := range intent.Relevant {
				if !seen[byKey[key]] {
					t.Errorf("relevant edition absent across all pages: %s", key)
				}
			}
		})
	}
}
