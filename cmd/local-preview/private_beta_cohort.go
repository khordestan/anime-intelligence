package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	betacohort "github.com/khordestan/anime-intelligence/docs/evidence/private-beta-offline-cohort"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
	"github.com/khordestan/anime-intelligence/internal/publicref"
)

type betaOfflineEdition struct {
	ID                     string
	Title                  string
	MediaType              string
	Status                 string
	Year                   int
	Season                 int32
	RegularEpisodes        *int
	Review                 string
	PrequelID              string
	HistoricalDayRows      int
	SelectedHistoricalDays map[int]string
	PremierePlan           *premiere.Plan
	ReviewedGenres         []string
	ReviewedStyles         []string
}

type betaOfflineReference struct {
	Version    int
	RecordedOn string
	Editions   []betaOfflineEdition
}

type previewCohortReport struct {
	Scope                string `json:"scope"`
	ReferenceVersion     int    `json:"referenceVersion"`
	ReferenceRecordedOn  string `json:"referenceRecordedOn"`
	ReferenceSHA256      string `json:"referenceSHA256"`
	ExactEditions        int    `json:"exactEditions"`
	KnownRegularTotals   int    `json:"knownRegularTotals"`
	UnknownRegularTotals int    `json:"unknownRegularTotals"`
	HistoricalDayRows    int    `json:"historicalDayRows"`
	PremierePlans        int    `json:"premierePlans"`
	ReviewedGenreTitles  int    `json:"reviewedGenreEditions"`
	StyleChecks          int    `json:"reviewedStyleChecks"`
	ExactFilterChecks    int    `json:"exactFilterChecks"`
	EpisodeScheduleRows  int    `json:"episodeScheduleRows"`
}

func auditPreviewCohort(ctx context.Context, output io.Writer, port int) error {
	return withPreviewReadAPI(ctx, port, func(get previewRead) error {
		reference, err := decodePreviewCohort(betacohort.Reader())
		if err != nil {
			return err
		}
		report, err := checkPreviewCohort(get, reference)
		if err != nil {
			return err
		}
		report.ReferenceSHA256 = betacohort.SHA256()
		return json.NewEncoder(output).Encode(report)
	})
}

func decodePreviewCohort(r io.Reader) (betaOfflineReference, error) {
	var ref betaOfflineReference
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&ref); err != nil || decoder.Decode(new(any)) != io.EOF {
		return betaOfflineReference{}, errors.New("could not read the frozen offline cohort")
	}
	if _, err := time.Parse(time.DateOnly, ref.RecordedOn); err != nil || ref.Version != 1 || len(ref.Editions) != 10 {
		return betaOfflineReference{}, errors.New("invalid frozen offline cohort header")
	}
	seen := map[string]bool{}
	for _, e := range ref.Editions {
		if !validCohortID(e.ID) || seen[e.ID] || !filepath.IsLocal(e.Review) || !strings.HasPrefix(e.Review, "docs/evidence/") ||
			e.Title == "" || !validAuditGroup(e.MediaType, e.Status) || e.ReviewedGenres == nil ||
			(e.PrequelID != "" && (!validCohortID(e.PrequelID) || e.PrequelID == e.ID)) ||
			(e.RegularEpisodes != nil && *e.RegularEpisodes < 1) ||
			e.HistoricalDayRows < len(e.SelectedHistoricalDays) ||
			(e.RegularEpisodes == nil && e.HistoricalDayRows > 0) ||
			(e.RegularEpisodes != nil && e.HistoricalDayRows > *e.RegularEpisodes) ||
			(e.PremierePlan != nil && !e.PremierePlan.ValidFor(e.Status, e.Year)) {
			return betaOfflineReference{}, errors.New("invalid or duplicate frozen cohort edition")
		}
		for n, day := range e.SelectedHistoricalDays {
			if _, err := time.Parse(time.DateOnly, day); err != nil || n < 1 || e.RegularEpisodes == nil || n > *e.RegularEpisodes {
				return betaOfflineReference{}, errors.New("invalid frozen cohort day")
			}
		}
		seen[e.ID] = true
	}
	return ref, nil
}

func validCohortID(value string) bool {
	var id pgtype.UUID
	return len(value) == 36 && id.Scan(value) == nil && id.Valid && id.String() == value
}

var previewCohortFilters = []struct {
	query string
	want  []string
}{
	{"q=Dorohedoro&genre=Fantasy", []string{"4fa88146-aab6-8122-ae84-427bdb2c35f9", "bb73c19f-0b71-8762-83b1-a3d59fddf51c"}},
	{"q=Frieren&genre=Adventure", []string{"9bbb50d1-b3eb-85cb-83c0-28ab4ad8ac9d"}},
	{"q=Shangri-La&genre=Action&style=In-game+progression", []string{"410351eb-3f58-8bc5-826c-9e471969addf"}},
}

// Compare a predeclared reviewed slice, not its aggregate size. Error text
// names the frozen case and failed field but never includes API response
// values. The receipt is written only after details and filters match.
func checkPreviewCohort(get previewRead, ref betaOfflineReference) (previewCohortReport, error) {
	var out previewCohortReport
	out.Scope = "offline-preview-frozen-catalog-cohort"
	out.ReferenceVersion = ref.Version
	out.ReferenceRecordedOn = ref.RecordedOn
	for _, e := range ref.Editions {
		var got store.CatalogDetails
		if err := get("/api/v1/anime/"+e.ID+"/details", &got); err != nil {
			return previewCohortReport{}, fmt.Errorf("reviewed edition %s could not be read: %w", e.ID, err)
		}
		if err := matchPreviewCohortEdition(e, got); err != nil {
			return previewCohortReport{}, fmt.Errorf("reviewed edition %s: %w", e.ID, err)
		}
		out.ExactEditions++
		if e.RegularEpisodes == nil {
			out.UnknownRegularTotals++
		} else {
			out.KnownRegularTotals++
		}
		out.HistoricalDayRows += len(got.ConfirmedEpisodeDates)
		if got.PremierePlan != nil {
			out.PremierePlans++
		}
		if len(got.Genres) > 0 {
			out.ReviewedGenreTitles++
		}
		if e.ReviewedStyles != nil {
			out.StyleChecks++
		}
	}
	for i, filter := range previewCohortFilters {
		var page struct {
			Items      []store.Anime
			NextCursor string
			NextOffset *int
		}
		if err := get("/api/v1/anime?"+filter.query, &page); err != nil {
			return previewCohortReport{}, fmt.Errorf("reviewed filter %d could not be read: %w", i+1, err)
		}
		ids := make([]string, 0, len(page.Items))
		for _, row := range page.Items {
			ids = append(ids, row.ID)
		}
		slices.Sort(ids)
		if page.NextCursor != "" || page.NextOffset != nil || !slices.Equal(ids, filter.want) {
			return previewCohortReport{}, fmt.Errorf("reviewed filter %d returned a different edition set", i+1)
		}
		out.ExactFilterChecks++
	}
	return out, nil
}

func matchPreviewCohortEdition(e betaOfflineEdition, got store.CatalogDetails) error {
	a := got.Anime
	if a.ID != e.ID || a.Title != e.Title || a.MediaType != e.MediaType || a.Status != e.Status ||
		a.ReleaseYear != e.Year || got.SeasonNumber != e.Season || got.PartNumber != 0 ||
		got.Provider == "" || got.Provider == demoProvider {
		return errors.New("catalog identity does not match the reviewed edition")
	}
	wantKnown, wantTotal := e.RegularEpisodes != nil, 0
	if wantKnown {
		wantTotal = *e.RegularEpisodes
	}
	if a.EpisodeCountKnown != wantKnown || a.EpisodeCount != wantTotal {
		return errors.New("regular episode total does not match the frozen review")
	}
	if e.PrequelID != "" && !slices.ContainsFunc(got.Relations, func(r store.CatalogRelation) bool {
		return r.Type == "PREQUEL" && r.AnimeID == e.PrequelID
	}) {
		return errors.New("reviewed prequel identity missing")
	}
	selected := map[int]string{}
	seen := map[int]bool{}
	for _, row := range got.ConfirmedEpisodeDates {
		_, dateErr := time.Parse(time.DateOnly, row.Date)
		if !wantKnown || row.Number < 1 || row.Number > wantTotal || seen[row.Number] || dateErr != nil || !publicref.Valid(row.Reference) {
			return errors.New("historical calendar evidence is outside the reviewed installment")
		}
		seen[row.Number] = true
		if _, check := e.SelectedHistoricalDays[row.Number]; check {
			selected[row.Number] = row.Date
		}
	}
	if len(got.ConfirmedEpisodeDates) != e.HistoricalDayRows || !maps.Equal(selected, e.SelectedHistoricalDays) {
		return errors.New("historical calendar days do not match the frozen review")
	}
	if len(got.Episodes) > 0 || !equalCohortPremierePlan(got.PremierePlan, e.PremierePlan) {
		return errors.New("premiere plan differs or episode schedule/confirmation rows are present")
	}
	genres := slices.Clone(got.Genres)
	slices.Sort(genres)
	if !slices.Equal(genres, e.ReviewedGenres) {
		return errors.New("genre labels do not match the frozen review")
	}
	if e.ReviewedStyles != nil {
		keys := make([]string, 0, len(got.CuratedFeatures))
		for _, feature := range got.CuratedFeatures {
			keys = append(keys, feature.Key)
			if !publicref.Valid(feature.PublicReference) {
				return errors.New("a reviewed style lacks a public citation")
			}
		}
		slices.Sort(keys)
		if !slices.Equal(keys, e.ReviewedStyles) || got.CuratedFeaturesTruncated {
			return errors.New("style evidence does not match the frozen review")
		}
	}
	return nil
}

func equalCohortPremierePlan(got, expected *premiere.Plan) bool {
	if got == nil || expected == nil {
		return got == expected
	}
	return *got == *expected
}
