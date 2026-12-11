package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/premiere"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

type catalogAnalysisFact struct {
	Field                    string                              `json:"field"`
	Values                   []string                            `json:"values"`
	EditionScopeMismatch     bool                                `json:"editionScopeMismatch,omitempty"`
	EpisodeCountContext      string                              `json:"episodeCountContext,omitempty"`
	Provider                 string                              `json:"provider,omitempty"`
	ObservedAt               *time.Time                          `json:"observedAt,omitempty"`
	Truncated                bool                                `json:"truncated,omitempty"`
	ConfirmedEpisodeDates    []store.CatalogConfirmedEpisodeDate `json:"confirmedEpisodeDates,omitempty"`
	EpisodeFacts             []analysisEpisodeFact               `json:"episodeFacts,omitempty"`
	ContinuityFacts          []analysisContinuityFact            `json:"continuityFacts,omitempty"`
	StaffCredits             []store.CatalogCredit               `json:"staffCredits,omitempty"`
	PremierePlan             *premiere.Plan                      `json:"premierePlan,omitempty"`
	Installment              *analysisInstallment                `json:"installment,omitempty"`
	CuratedFeatures          []store.CuratedCatalogFeature       `json:"curatedFeatures,omitempty"`
	RequestedCuratedFeatures []requestedCuratedFeature           `json:"requestedCuratedFeatures,omitempty"`
}

type analysisInstallment struct {
	SeasonNumber int32 `json:"seasonNumber"`
	PartNumber   int32 `json:"partNumber,omitempty"`
}

type analysisEpisodeFact struct {
	Number   int       `json:"number"`
	Track    string    `json:"track"`
	Time     time.Time `json:"time"`
	Provider string    `json:"provider,omitempty"`
}

type analysisContinuityFact struct {
	AnimeID   string   `json:"animeId"`
	Title     string   `json:"title"`
	Relation  string   `json:"relation"`
	Providers []string `json:"providers"`
}

type catalogAnalysisTitle struct {
	AnimeID  string                `json:"animeId"`
	Title    string                `json:"title"`
	Evidence []catalogAnalysisFact `json:"evidence"`
}

type catalogComparison struct {
	Field      string   `json:"field"`
	Difference int      `json:"difference"`
	AnimeIDs   []string `json:"animeIds"`
}

type catalogSharedEvidence struct {
	Field  string   `json:"field"`
	Values []string `json:"values"`
}

var analysisFields = []struct {
	key   string
	words []string
}{
	{"mediaType", []string{"format", "movie", "film", "series", "tv", "type"}},
	{"releaseYear", []string{"year", "date", "when", "released", "premiered"}},
	{"episodeCount", []string{"episode", "episodes", "length", "count"}},
	{"status", []string{"status", "finished", "ongoing", "cancelled", "announced", "airing"}},
	{"genres", []string{"genre", "genres", "category", "categories"}},
	{"studios", []string{"studio", "studios", "animated", "production"}},
	{"nativeTitle", []string{"native", "japanese"}},
	{"season", []string{"quarter", "season", "winter", "spring", "summer", "fall", "autumn"}},
	{"installment", []string{"installment", "installments", "season", "split", "part", "parts"}},
	{"demographics", []string{"demographic", "demographics"}},
	{"staffCredits", []string{"staff", "director", "directors", "directed", "writer", "writers"}},
	{"curatedFeatures", []string{"feature", "features", "trait", "traits", "taxonomy"}},
	{"confirmedReleases", []string{"confirmed", "released", "premiered"}},
	{"upcomingSchedule", []string{"schedule", "scheduled", "airdate", "airdates", "upcoming"}},
	{"continuity", []string{"continuity", "prequel", "prequels", "sequel", "sequels"}},
}

type analysisReleaseScope struct {
	EpisodeNumber *int   `json:"episodeNumber,omitempty"`
	Track         string `json:"track,omitempty"`
}

func (scope analysisReleaseScope) valid() bool {
	if scope.EpisodeNumber != nil && (*scope.EpisodeNumber < 1 || *scope.EpisodeNumber > 100000) {
		return false
	}
	switch scope.Track {
	case "", "RAW", "SUB", "DUB", "UNKNOWN":
		return true
	default:
		return false
	}
}

func (scope analysisReleaseScope) active() bool {
	return scope.EpisodeNumber != nil || scope.Track != ""
}

func (scope analysisReleaseScope) matches(episode store.CatalogEpisode) bool {
	return (scope.EpisodeNumber == nil || episode.Number == *scope.EpisodeNumber) &&
		(scope.Track == "" || episode.Track == scope.Track)
}

type CatalogFieldSelector func(context.Context, string, []string) ([]string, string, error)

var ErrAnalysisCapacity = errors.New("analysis capacity reached")

func (h *Handler) Analyze(w http.ResponseWriter, r *http.Request) {
	h.AnalyzeWithSelector(w, r, nil)
}

func (h *Handler) AnalyzeWithSelector(w http.ResponseWriter, r *http.Request, selector CatalogFieldSelector) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	var request struct {
		Question     *string               `json:"question"`
		Topics       []string              `json:"topics,omitempty"`
		AnimeIDs     []string              `json:"animeIds"`
		ReleaseScope *analysisReleaseScope `json:"releaseScope,omitempty"`
	}
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF ||
		len(request.AnimeIDs) < 1 || len(request.AnimeIDs) > 2 {
		writeError(w, http.StatusBadRequest, "invalid_catalog_question", "Select one or two anime and provide a question or topics")
		return
	}
	var scope analysisReleaseScope
	if request.ReleaseScope != nil {
		scope = *request.ReleaseScope
		if !scope.valid() || !scope.active() {
			writeError(w, http.StatusBadRequest, "invalid_catalog_question", "Choose a valid episode number or release track")
			return
		}
	}
	allowed := allowedAnalysisFields(scope)
	var fields []string
	var matched bool
	var requested []requestedCuratedFeature
	if request.Topics != nil {
		var valid bool
		fields, matched, valid = validateSelectedFields(allowedDeterministicAnalysisFields(scope), request.Topics)
		if selector != nil || request.Question != nil || !matched || !valid || len(fields) > 4 {
			writeError(w, http.StatusBadRequest, "invalid_catalog_question", "Choose one to four different supported topics for direct evidence")
			return
		}
	} else {
		if request.Question == nil || len(*request.Question) > 400 || strings.TrimSpace(*request.Question) == "" {
			writeError(w, http.StatusBadRequest, "invalid_catalog_question", "Enter a question or choose topics")
			return
		}
		if selector == nil {
			fields, matched, requested = resolveAnalysisQuestion(*request.Question, scope, allowed)
		}
	}
	for i, id := range request.AnimeIDs {
		if !validUUID(id) {
			writeError(w, http.StatusBadRequest, "invalid_id", "Anime ID must be a UUID")
			return
		}
		request.AnimeIDs[i] = strings.ToLower(id)
	}
	if len(request.AnimeIDs) == 2 && request.AnimeIDs[0] == request.AnimeIDs[1] {
		writeError(w, http.StatusBadRequest, "duplicate_anime", "Select different anime to compare")
		return
	}
	data, ok := h.data.(store.DetailedCatalog)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "catalog_unavailable", "Catalog facts are unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	detailsList := make([]store.CatalogDetails, 0, len(request.AnimeIDs))
	var featureKeys []string
	for _, feature := range requested {
		featureKeys = append(featureKeys, feature.Key)
	}
	exactCatalog, canScopeFeatures := data.(store.ExactFeatureCatalog)
	for _, id := range request.AnimeIDs {
		var details store.CatalogDetails
		var found bool
		var err error
		if len(featureKeys) != 0 && canScopeFeatures {
			details, found, err = exactCatalog.CatalogDetailsWithExactFeatures(ctx, id, featureKeys)
		} else {
			details, found, err = data.CatalogDetails(ctx, id)
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "catalog_read_failed", "Could not read catalog facts")
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "anime_not_found", "Anime was not found")
			return
		}
		if len(detailsList) > 0 && detailsList[0].Anime.ID == details.Anime.ID {
			writeError(w, http.StatusBadRequest, "invalid_catalog_question", "Choose different canonical titles for comparison")
			return
		}
		detailsList = append(detailsList, details)
	}
	cancel()

	engine := "catalog-facts-v1"
	var model string
	if selector != nil {
		selected, selectedModel, err := selector(r.Context(), *request.Question, slices.Clone(allowed))
		if errors.Is(err, ErrAnalysisCapacity) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "analysis_capacity", "Model-assisted analysis is busy")
			return
		}
		fields, matched, ok = validateSelectedFields(allowed, selected)
		if err != nil || !ok || strings.TrimSpace(selectedModel) == "" || len(selectedModel) > 128 {
			writeError(w, http.StatusBadGateway, "analysis_provider_failed", "Model-assisted analysis is unavailable")
			return
		}
		engine, model = "model-selected-catalog-facts-v1", selectedModel
	}
	// Question wording can withhold an answer but never infer or override typed scope.
	needsReleaseScope := false
	var editionScope analysisEditionScope
	var namedEditionQuestion string
	if request.Question != nil {
		editionScope = analysisQuestionEdition(*request.Question)
		namedEditionQuestion = normalizedAnalysisEditionTitle(*request.Question)
		q := normalizeAnalysisQuestion(*request.Question, true)
		needsReleaseScope = hasReleaseQuestionCue(q) && (releaseQuestionNeedsTrackSelection(q, scope.Track) ||
			releaseQuestionNeedsEpisodeSelection(*request.Question, scope.EpisodeNumber))
	}
	asOf := time.Now().UTC()
	continuity, hasContinuity := h.data.(store.ContinuityCatalog)
	evidenceCtx, cancelEvidence := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancelEvidence()
	items := make([]catalogAnalysisTitle, 0, len(detailsList))
	for _, details := range detailsList {
		item := catalogAnalysisTitle{AnimeID: details.Anime.ID, Title: details.Anime.Title}
		editionConflict := editionScope.conflicts(details) || analysisNamedRelatedEditionMismatch(namedEditionQuestion, details)
		for _, field := range fields {
			if editionConflict && analysisFieldRequiresMatchingEdition(field) {
				item.Evidence = append(item.Evidence, catalogAnalysisFact{Field: field, Values: []string{}, EditionScopeMismatch: true})
				continue
			}
			if needsReleaseScope && isReleaseEvidenceField(field) {
				item.Evidence = append(item.Evidence, catalogAnalysisFact{Field: field, Values: []string{}})
				continue
			}
			fact := projectAnalysisFact(details, field, asOf, scope)
			if field == "curatedFeatures" && len(requested) != 0 {
				scopeCuratedFact(&fact, requested)
			}
			if field == "continuity" && hasContinuity {
				graph, found, err := continuity.CatalogContinuity(evidenceCtx, details.Anime.ID)
				if err != nil {
					writeError(w, http.StatusInternalServerError, "catalog_read_failed", "Could not read catalog continuity")
					return
				}
				if found {
					fact.ContinuityFacts, fact.Truncated = directAnalysisContinuity(graph)
				}
			}
			item.Evidence = append(item.Evidence, fact)
		}
		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, struct {
		Engine         string                  `json:"engine"`
		Model          string                  `json:"model,omitempty"`
		TopicMatched   bool                    `json:"topicMatched"`
		Items          []catalogAnalysisTitle  `json:"items"`
		Comparisons    []catalogComparison     `json:"comparisons,omitempty"`
		SharedEvidence []catalogSharedEvidence `json:"sharedEvidence,omitempty"`
	}{Engine: engine, Model: model, TopicMatched: matched, Items: items, Comparisons: compareAnalysisFacts(items), SharedEvidence: sharedAnalysisEvidence(items)})
}

// Genre labels and curated observations are scoped to one reviewed edition
// just like temporal evidence. A caller selecting a different edition must
// not receive its labels merely because the same franchise is in view.
func analysisFieldRequiresMatchingEdition(field string) bool {
	return isReleaseEvidenceField(field) || field == "episodeCount" || field == "releaseYear" ||
		field == "genres" || field == "curatedFeatures"
}

func isReleaseEvidenceField(field string) bool {
	return field == "confirmedReleases" || field == "upcomingSchedule" || field == finalEpisodeDateField
}

// compareAnalysisFacts reports the first title's value minus the second's.
// Only fields with two known numeric values can support these differences.
func compareAnalysisFacts(items []catalogAnalysisTitle) []catalogComparison {
	if len(items) != 2 {
		return nil
	}
	var comparisons []catalogComparison
	for _, first := range items[0].Evidence {
		if first.Field != "episodeCount" && first.Field != "releaseYear" {
			continue
		}
		index := slices.IndexFunc(items[1].Evidence, func(fact catalogAnalysisFact) bool { return fact.Field == first.Field })
		if index < 0 {
			continue
		}
		second := items[1].Evidence[index]
		if len(first.Values) != 1 || len(second.Values) != 1 {
			continue
		}
		left, leftErr := strconv.Atoi(first.Values[0])
		right, rightErr := strconv.Atoi(second.Values[0])
		if leftErr == nil && rightErr == nil {
			comparisons = append(comparisons, catalogComparison{
				Field: first.Field, Difference: left - right, AnimeIDs: []string{items[0].AnimeID, items[1].AnimeID},
			})
		}
	}
	return comparisons
}

// Compare only the bounded evidence returned for both titles. With incomplete
// lists, a shared value is still grounded in both sources.
func sharedAnalysisEvidence(items []catalogAnalysisTitle) []catalogSharedEvidence {
	if len(items) != 2 {
		return nil
	}
	var shared []catalogSharedEvidence
	for _, first := range items[0].Evidence {
		if first.Field != "genres" && first.Field != "studios" {
			continue
		}
		index := slices.IndexFunc(items[1].Evidence, func(fact catalogAnalysisFact) bool {
			return fact.Field == first.Field
		})
		if index < 0 {
			continue
		}
		var values []string
		for _, value := range first.Values {
			sameLabel := func(candidate string) bool { return strings.EqualFold(value, candidate) }
			if slices.ContainsFunc(items[1].Evidence[index].Values, sameLabel) && !slices.ContainsFunc(values, sameLabel) {
				values = append(values, value)
			}
		}
		if len(values) > 0 {
			shared = append(shared, catalogSharedEvidence{Field: first.Field, Values: values})
		}
	}
	return shared
}

func allowedAnalysisFields(scope analysisReleaseScope) []string {
	if scope.active() {
		return []string{"confirmedReleases", "upcomingSchedule"}
	}
	return allAnalysisFields()
}

func selectScopedAnalysisFields(question string, scope analysisReleaseScope, allowed []string) ([]string, bool) {
	fields, matched, _ := resolveAnalysisQuestion(question, scope, allowed)
	return fields, matched
}

func resolveAnalysisQuestion(question string, scope analysisReleaseScope, allowed []string) ([]string, bool, []requestedCuratedFeature) {
	if !scope.active() && asksRecordedFinalEpisodeDate(question) {
		return []string{finalEpisodeDateField}, true, nil
	}
	fields, matched := selectAnalysisFields(question, scope.active())
	requested := requestedProgression(question)
	if !scope.active() {
		if len(requested) == 0 {
			return fields, matched, nil
		}
		if !matched {
			return []string{"curatedFeatures"}, true, requested
		}
		if !slices.Contains(fields, "curatedFeatures") {
			fields = append(fields, "curatedFeatures")
			fields, _, _ = validateSelectedFields(allowed, fields)
		}
		return fields, true, requested
	}
	fields = slices.DeleteFunc(fields, func(field string) bool { return !slices.Contains(allowed, field) })
	if !matched || len(fields) == 0 {
		_, unsupportedPersianCount := selectPersianAnalysisFields(question, true)
		_, unsupportedEnglishCount := removeUnsupportedEnglishEpisodeCount(question)
		return allowed, !unsupportedPersianCount && !unsupportedEnglishCount && len(requested) == 0, nil
	}
	return fields, true, nil
}

func selectAnalysisFields(question string, releaseScoped bool) ([]string, bool) {
	if fields, unsupportedCount := selectPersianAnalysisFields(question, releaseScoped); len(fields) != 0 {
		return fields, true
	} else if unsupportedCount {
		return analysisFallbackWithoutEpisodeTotal(), false
	}
	if remaining, unsupportedCount := removeUnsupportedEnglishEpisodeCount(question); unsupportedCount {
		// Select only independently supported clauses. A release-progress
		// qualifier must not turn into a date, schedule or catalog total.
		if len(remaining) != 0 {
			if fields, matched := selectEnglishAnalysisFields(remaining, releaseScoped); matched {
				return fields, true
			}
		}
		return analysisFallbackWithoutEpisodeTotal(), false
	}
	return selectEnglishAnalysisFields(question, releaseScoped)
}

func analysisFallbackWithoutEpisodeTotal() []string {
	return slices.DeleteFunc(allAnalysisFields(), func(field string) bool { return field == "episodeCount" })
}

func removeUnsupportedEnglishEpisodeCount(question string) (string, bool) {
	normalized := strings.Join(strings.FieldsFunc(strings.ToLower(question), func(r rune) bool {
		return !unicode.IsLetter(r)
	}), " ")
	containsAny := func(s string, phrases ...string) bool {
		return slices.ContainsFunc(phrases, func(phrase string) bool { return strings.Contains(s, " "+phrase+" ") })
	}
	clauses := strings.Split(normalized, " and ")
	remaining := slices.DeleteFunc(clauses, func(clause string) bool {
		q := " " + clause + " "
		if !containsAny(q, "episode", "episodes") ||
			!containsAny(q, "how many", "number of", "episode count", "episodes count", "count of") {
			return false
		}
		// Track-specific totals are not the edition total. Neither partial
		// release evidence nor a known catalog count establishes them.
		if containsAny(q, "dub", "dubs", "dubbed", "dubbing", "sub", "subs",
			"subbed", "subtitled", "subtitles", "raw") {
			return true
		}
		return containsAny(q, "have aired", "has aired", "were aired", "aired episodes",
			"been aired", "are airing", "have come out", "already out",
			"been released", "were released", "released episodes", "already released",
			"so far", "to date", "as of now", "already aired", "still to air",
			"left to air", "are left", "episodes left", "remaining", "remain",
			"unreleased episodes", "unaired episodes", "already available")
	})
	return strings.Join(remaining, " and "), len(remaining) != len(clauses)
}

func selectEnglishAnalysisFields(question string, releaseScoped bool) ([]string, bool) {
	words := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool { return !unicode.IsLetter(r) })
	phrase := " " + strings.Join(words, " ") + " "
	phrase = strings.ReplaceAll(phrase, " season of the year ", " quarter ")
	phrase = strings.ReplaceAll(phrase, " feature film ", " film ")
	phrase = strings.ReplaceAll(phrase, " feature films ", " film ")
	phrase = strings.ReplaceAll(phrase, " direct follow up ", " continuity ")
	phrase = strings.ReplaceAll(phrase, " direct follow ups ", " continuity ")
	tokens := make(map[string]bool, len(words))
	for _, word := range strings.Fields(phrase) {
		tokens[word] = true
	}
	asksFormat := tokens["format"] || tokens["type"] || strings.Contains(phrase, " kind of anime ") ||
		(tokens["classify"] && tokens["anime"] && !tokens["genre"] && !tokens["genres"])
	asksNativeTitle := strings.Contains(phrase, " original language title ")
	asksQuarter := tokens["quarter"]
	asksEpisodeCount := tokens["count"] || tokens["total"] || strings.Contains(phrase, " how many episodes ")
	asksConfirmedDate := (tokens["confirmed"] && (tokens["date"] || tokens["dates"] || tokens["day"] || tokens["days"])) ||
		(tokens["day"] && (strings.Contains(phrase, " come out ") || strings.Contains(phrase, " came out ") || tokens["released"]))
	// Calendar questions with a clear tense should not turn into a title
	// year, installment count, or the opposite release-evidence topic.
	// Episode/track restrictions still come only from the typed scope.
	comeOut := strings.Contains(phrase, " come out ")
	cameOut := strings.Contains(phrase, " came out ")
	asksTime := tokens["when"] || tokens["date"] || tokens["day"]
	episodeContext := releaseScoped || tokens["episode"] || tokens["episodes"]
	asksPastEpisodeDate := episodeContext && asksTime && (cameOut ||
		strings.Contains(phrase, " was released ") || strings.Contains(phrase, " were released ") ||
		strings.Contains(phrase, " was it released ") || strings.Contains(phrase, " were they released ") ||
		tokens["did"] && (comeOut || tokens["air"] || tokens["release"] || tokens["premiere"]))
	explicitFuture := tokens["will"] || tokens["planned"] || tokens["scheduled"] || tokens["upcoming"]
	asksFutureDate := asksTime && (explicitFuture && (comeOut || tokens["air"] || tokens["airing"] ||
		tokens["release"] || tokens["released"] || tokens["premiere"]) ||
		(tokens["does"] || tokens["is"]) && (comeOut || tokens["air"] || tokens["airing"] || tokens["premiere"]))
	asksPrice := tokens["price"] || tokens["pricing"] || (tokens["cost"] && tokens["rent"])
	asksEpisodeOpinion := (tokens["best"] && tokens["ending"]) || strings.Contains(phrase, " most heartbreaking ")
	if asksFormat {
		tokens["format"] = true
	}
	if asksNativeTitle {
		tokens["native"] = true
	}
	if asksConfirmedDate || asksPastEpisodeDate {
		tokens["confirmed"] = true
	}
	if asksFutureDate {
		tokens["airdate"] = true
	}
	if releaseScoped {
		availability := strings.Contains(phrase, " become available ")
		future := tokens["will"] || tokens["planned"] || tokens["scheduled"] || tokens["upcoming"]
		if strings.Contains(phrase, " became available ") || (tokens["did"] && (availability || tokens["release"])) ||
			(tokens["release"] && !future) {
			tokens["released"] = true
		}
		if strings.Contains(phrase, " air date ") || strings.Contains(phrase, " air dates ") ||
			(future && (availability || tokens["release"] || tokens["air"] || tokens["airing"])) {
			tokens["airdate"] = true
		}
	}
	// Titles can have a premiere year without episode-level confirmations.
	// Keep explicitly requested release evidence and scoped release questions.
	titleYear := (tokens["year"] || tokens["when"]) && !releaseScoped &&
		!tokens["confirmed"] && !tokens["episode"] && !tokens["episodes"] &&
		!tokens["sub"] && !tokens["dub"] && !tokens["raw"] && !tokens["track"]
	var selected []string
	for _, field := range analysisFields {
		switch field.key {
		case "confirmedReleases":
			if titleYear || (asksFutureDate && !asksConfirmedDate && !asksPastEpisodeDate) {
				continue
			}
		case "mediaType":
			if !asksFormat && (asksNativeTitle || tokens["studio"] || tokens["studios"] || asksPrice) {
				continue
			}
		case "season":
			if (asksFutureDate || asksPastEpisodeDate) && !asksQuarter &&
				!tokens["winter"] && !tokens["spring"] && !tokens["summer"] && !tokens["fall"] && !tokens["autumn"] {
				continue
			}
		case "installment":
			if (asksFutureDate || asksPastEpisodeDate) && !tokens["installment"] && !tokens["number"] && !tokens["split"] {
				continue
			}
			if asksQuarter && !tokens["installment"] && !tokens["part"] && !tokens["parts"] && !tokens["number"] {
				continue
			}
		case "releaseYear":
			if (asksConfirmedDate || asksPastEpisodeDate || asksFutureDate) && !tokens["year"] {
				continue
			}
		case "episodeCount":
			if (asksConfirmedDate || asksPastEpisodeDate || asksFutureDate || asksEpisodeOpinion) && !asksEpisodeCount {
				continue
			}
		}
		for _, word := range field.words {
			if tokens[word] {
				selected = append(selected, field.key)
				break
			}
		}
	}
	matched := len(selected) > 0
	if !matched {
		selected = allAnalysisFields()
	}
	return selected, matched
}

func allAnalysisFields() []string {
	selected := make([]string, 0, len(analysisFields))
	for _, field := range analysisFields {
		selected = append(selected, field.key)
	}
	return selected
}

func validateSelectedFields(allowed, selected []string) ([]string, bool, bool) {
	if len(selected) == 0 {
		return allowed, false, true
	}
	chosen := make(map[string]bool, len(allowed))
	for _, key := range selected {
		if chosen[key] || !slices.Contains(allowed, key) {
			return nil, false, false
		}
		chosen[key] = true
	}
	fields := make([]string, 0, len(selected))
	for _, field := range allowed {
		if chosen[field] {
			fields = append(fields, field)
		}
	}
	return fields, true, true
}

func projectAnalysisFact(details store.CatalogDetails, field string, asOf time.Time, scope analysisReleaseScope) catalogAnalysisFact {
	fact := catalogAnalysisFact{Field: field, Values: []string{}}
	switch field {
	case "mediaType":
		if details.Anime.MediaType != "" && details.Anime.MediaType != "UNKNOWN" {
			fact.Values = []string{details.Anime.MediaType}
		}
	case "releaseYear":
		if details.Anime.ReleaseYear != 0 {
			fact.Values = []string{strconv.Itoa(details.Anime.ReleaseYear)}
		}
	case "episodeCount":
		if details.Anime.EpisodeCountKnown {
			fact.Values = []string{strconv.Itoa(details.Anime.EpisodeCount)}
		} else if details.Anime.MediaType == "MOVIE" {
			fact.EpisodeCountContext = "film"
		}
	case "status":
		if details.Anime.Status != "" && details.Anime.Status != "UNKNOWN" {
			fact.Values = []string{details.Anime.Status}
		}
	case "genres":
		fact.Values = append(fact.Values, details.Genres...)
	case "studios":
		fact.Values = append(fact.Values, details.Studios...)
	case "nativeTitle":
		if details.Anime.NativeTitle != "" {
			fact.Values = []string{details.Anime.NativeTitle}
		}
	case "season":
		if details.Anime.Season != "" {
			fact.Values = []string{details.Anime.Season}
		}
	case "demographics":
		fact.Values = append(fact.Values, details.Demographics...)
	case "installment":
		if details.SeasonNumber > 0 {
			fact.Installment = &analysisInstallment{SeasonNumber: details.SeasonNumber, PartNumber: details.PartNumber}
			fact.Provider, fact.ObservedAt = details.Provider, details.ObservedAt
		}
		return fact
	case "curatedFeatures":
		fact.CuratedFeatures, fact.Truncated = details.CuratedFeatures, details.CuratedFeaturesTruncated
		return fact
	case "staffCredits":
		if len(details.StaffCredits) > 0 {
			const maxCredits = 20
			fact.StaffCredits = details.StaffCredits[:min(len(details.StaffCredits), maxCredits)]
			fact.Truncated = len(details.StaffCredits) > maxCredits
			fact.Provider, fact.ObservedAt = details.Provider, details.ObservedAt
		}
		return fact
	case finalEpisodeDateField:
		if !scope.active() {
			fact.ConfirmedEpisodeDates = recordedFinalEpisodeDate(details, asOf)
		}
		return fact
	case "confirmedReleases", "upcomingSchedule":
		fact.EpisodeFacts, fact.Truncated = analysisEpisodeFacts(details.Episodes, field == "confirmedReleases", asOf, scope)
		if field == "upcomingSchedule" && !scope.active() && details.PremierePlan.ValidFor(details.Anime.Status, details.Anime.ReleaseYear) &&
			details.PremierePlan.NotPassed(asOf) {
			fact.PremierePlan = details.PremierePlan
		}
		if field == "confirmedReleases" && scope.Track == "" {
			var datesTruncated bool
			fact.ConfirmedEpisodeDates, datesTruncated = analysisEpisodeDates(details.ConfirmedEpisodeDates, asOf, scope.EpisodeNumber)
			fact.Truncated = fact.Truncated || datesTruncated
		}
		return fact
	}
	if len(fact.Values) == 0 {
		return fact
	}
	const maxValues = 20
	if len(fact.Values) > maxValues {
		fact.Values = fact.Values[:maxValues]
		fact.Truncated = true
	}
	fact.Provider, fact.ObservedAt = details.Provider, details.ObservedAt
	for _, source := range details.FieldSources {
		if source.Field == field {
			fact.Provider, fact.ObservedAt = source.Provider, source.ObservedAt
			break
		}
	}
	return fact
}

func analysisEpisodeDates(dates []store.CatalogConfirmedEpisodeDate, asOf time.Time, episodeNumber *int) ([]store.CatalogConfirmedEpisodeDate, bool) {
	var facts []store.CatalogConfirmedEpisodeDate
	day := asOf.UTC().Format(time.DateOnly)
	for _, item := range dates {
		if item.Date <= day && (episodeNumber == nil || item.Number == *episodeNumber) {
			facts = append(facts, item)
		}
	}
	slices.SortFunc(facts, func(a, b store.CatalogConfirmedEpisodeDate) int {
		if order := cmp.Compare(b.Date, a.Date); order != 0 {
			return order
		}
		return cmp.Compare(a.Number, b.Number)
	})
	const maxFacts = 20
	return facts[:min(len(facts), maxFacts)], len(facts) > maxFacts
}

func analysisEpisodeFacts(episodes []store.CatalogEpisode, confirmed bool, asOf time.Time, scope analysisReleaseScope) ([]analysisEpisodeFact, bool) {
	var facts []analysisEpisodeFact
	for _, episode := range episodes {
		if !scope.matches(episode) {
			continue
		}
		var timestamp *time.Time
		if confirmed {
			if episode.ReleasedAt == nil || episode.ReleasedAt.After(asOf) {
				continue
			}
			timestamp = episode.ReleasedAt
		} else {
			if episode.ReleasedAt != nil || episode.ScheduledAt == nil || episode.ScheduledAt.Before(asOf) {
				continue
			}
			timestamp = episode.ScheduledAt
		}
		facts = append(facts, analysisEpisodeFact{Number: episode.Number, Track: episode.Track, Time: timestamp.UTC(), Provider: episode.Provider})
	}
	slices.SortFunc(facts, func(a, b analysisEpisodeFact) int {
		if order := a.Time.Compare(b.Time); order != 0 {
			if confirmed {
				return -order
			}
			return order
		}
		if order := cmp.Compare(a.Number, b.Number); order != 0 {
			return order
		}
		return cmp.Compare(a.Track, b.Track)
	})
	const maxFacts = 20
	if len(facts) > maxFacts {
		return facts[:maxFacts], true
	}
	return facts, false
}

// Only an explicit edge touching the selected title supports a direct relation.
func directAnalysisContinuity(graph store.Continuity) ([]analysisContinuityFact, bool) {
	titles := make(map[string]string, len(graph.Nodes))
	for _, node := range graph.Nodes {
		titles[node.ID] = node.Title
	}
	const maxFacts = 20
	var facts []analysisContinuityFact
	for _, edge := range graph.Edges {
		var id, relation string
		switch {
		case edge.ToID == graph.RootID:
			id, relation = edge.FromID, "PREQUEL"
		case edge.FromID == graph.RootID:
			id, relation = edge.ToID, "SEQUEL"
		default:
			continue
		}
		title, found := titles[id]
		if !found || id == graph.RootID {
			continue
		}
		if len(facts) == maxFacts {
			return facts, true
		}
		facts = append(facts, analysisContinuityFact{AnimeID: id, Title: title, Relation: relation, Providers: edge.Providers})
	}
	return facts, graph.Truncated
}
