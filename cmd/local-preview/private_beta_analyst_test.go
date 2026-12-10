package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

type betaAnalystScope struct {
	EpisodeNumber int    `json:"episodeNumber,omitempty"`
	Track         string `json:"track,omitempty"`
}

type betaAnalystCase struct {
	ID, Question, AnimeID, Kind, Field, Value, Reference, FeatureKey string
	ReleaseScope                                                     *betaAnalystScope
}

type betaAnalystFact struct {
	Field                 string
	Values                []string
	Provider              string
	ConfirmedEpisodeDates []store.CatalogConfirmedEpisodeDate
	EpisodeFacts          []json.RawMessage
	PremierePlan          *premiere.Plan
	CuratedFeatures       []store.CuratedCatalogFeature
}

func TestFreshPreviewPrivateBetaAnalystEvidence(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	f, err := os.Open("docs/evidence/private-beta-offline-cohort/analyst-judgments.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var suite struct {
		Version    int
		RecordedOn string
		Cases      []betaAnalystCase
	}
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&suite); err != nil || decoder.Decode(new(any)) != io.EOF ||
		suite.Version != 1 || len(suite.Cases) != 16 {
		t.Fatalf("invalid frozen analyst fixture: %v", err)
	}

	if _, err := time.Parse(time.DateOnly, suite.RecordedOn); err != nil {
		t.Fatal("invalid frozen review date")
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
	router := httpapi.NewLocalPreviewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), db, 3000)
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, c := range suite.Cases {
		t.Run(c.ID, func(t *testing.T) {
			if c.ID == "" || seen[c.ID] || c.Question == "" || c.AnimeID == "" || c.Field == "" {
				t.Fatal("duplicate case or missing exact question, title or field")
			}
			seen[c.ID] = true
			input, err := json.Marshal(struct {
				Question     string            `json:"question"`
				AnimeIDs     []string          `json:"animeIds"`
				ReleaseScope *betaAnalystScope `json:"releaseScope,omitempty"`
			}{Question: c.Question, AnimeIDs: []string{c.AnimeID}, ReleaseScope: c.ReleaseScope})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", bytes.NewReader(input))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			var result struct {
				Engine, Model string
				TopicMatched  bool
				Items         []struct {
					AnimeID  string
					Evidence []betaAnalystFact
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &result); rec.Code != http.StatusOK || err != nil ||
				result.Engine != "catalog-facts-v1" || result.Model != "" || len(result.Items) != 1 ||
				result.Items[0].AnimeID != c.AnimeID {
				t.Fatalf("unexpected deterministic HTTP result for %s: %d %v", c.ID, rec.Code, err)
			}
			facts := result.Items[0].Evidence
			if c.Kind == "unmatched" {
				if result.TopicMatched || slices.ContainsFunc(facts, func(f betaAnalystFact) bool { return f.Field == c.Field }) {
					t.Fatal("unsupported track count returned the edition total")
				}
				counts["unsupported"]++
				return
			}
			if !result.TopicMatched || len(facts) != 1 || facts[0].Field != c.Field {
				t.Fatalf("expected only the reviewed evidence field %q; got matched=%v %+v", c.Field, result.TopicMatched, facts)
			}
			if c.Kind == "plan" && time.Now().UTC().Format("2006-01") > c.Value {
				c.Kind = "unknown" // The recorded plan must disappear after its published month.
			}
			f := facts[0]
			if len(f.EpisodeFacts) != 0 ||
				c.Kind != "value" && len(f.Values) != 0 ||
				c.Kind != "day" && len(f.ConfirmedEpisodeDates) != 0 ||
				c.Kind != "plan" && f.PremierePlan != nil ||
				c.Kind != "style" && len(f.CuratedFeatures) != 0 {
				t.Fatalf("answer added unsupported evidence: %+v", f)
			}
			switch c.Kind {
			case "value":
				if !slices.Equal(f.Values, []string{c.Value}) || f.Provider == "" {
					t.Fatal("unattributed or incorrect known value")
				}
			case "day":
				if c.ReleaseScope == nil || len(f.ConfirmedEpisodeDates) != 1 {
					t.Fatal("missing or ambiguous historical day")
				}
				got := f.ConfirmedEpisodeDates[0]
				if got.Number != c.ReleaseScope.EpisodeNumber || got.Date != c.Value || got.Reference != c.Reference {
					t.Fatalf("wrong historical day or primary citation: %+v", got)
				}
			case "plan":
				if f.PremierePlan == nil || f.PremierePlan.Period != c.Value || f.PremierePlan.Reference != c.Reference {
					t.Fatal("incorrect month precision or plan citation")
				}
			case "style":
				if len(f.CuratedFeatures) != 1 || f.CuratedFeatures[0].Key != c.FeatureKey ||
					f.CuratedFeatures[0].PublicReference != c.Reference {
					t.Fatalf("wrong context or missing public style citation: %+v", f.CuratedFeatures)
				}
			case "unknown":
			default:
				t.Fatalf("unrecognized expected result kind %q", c.Kind)
			}
			counts[c.Kind]++
		})
	}
	if !t.Failed() {
		t.Logf("offline private beta analyst: %d exact bilingual cases; %d value, %d dated, %d planned, %d styled, %d unknown, %d unmatched", len(seen), counts["value"], counts["day"], counts["plan"], counts["style"], counts["unknown"], counts["unsupported"])
	}
}
