package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/store"
)

type analysisCatalog struct {
	store.Repository
}

func (analysisCatalog) CatalogDetails(_ context.Context, id string) (store.CatalogDetails, bool, error) {
	return store.CatalogDetails{
		Anime:               store.Anime{ID: id, Title: "Synthetic title", NativeTitle: "Synthetic native", Season: "SPRING", EpisodeCountKnown: true, Synopsis: "Hidden story"},
		Provider:            "base",
		FieldSources:        []store.CatalogFieldSource{{Field: "episodeCount", Mode: "SELECT", Provider: "reviewed"}, {Field: "season", Mode: "SELECT", Provider: "reviewed-season"}},
		Demographics:        []string{"Synthetic demographic"},
		Themes:              []string{"Hidden theme"},
		StaffCredits:        []store.CatalogCredit{{Name: "Synthetic staff", Role: "Director"}},
		HasCharacterCredits: true,
	}, true, nil
}

func TestAnalyzeReturnsOnlySelectedCatalogEvidence(t *testing.T) {
	handler := NewHandler(analysisCatalog{})
	const id = "10000000-0000-4000-8000-000000000001"
	request := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog",
		strings.NewReader(`{"question":"How many episodes?","animeIds":["`+id+`"]}`))
	response := httptest.NewRecorder()
	handler.Analyze(response, request)
	var payload struct {
		Engine       string
		TopicMatched bool
		Items        []catalogAnalysisTitle
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &payload) != nil ||
		payload.Engine != "catalog-facts-v1" || !payload.TopicMatched || len(payload.Items) != 1 {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body)
	}
	facts := payload.Items[0].Evidence
	if len(facts) != 1 || facts[0].Field != "episodeCount" || len(facts[0].Values) != 1 ||
		facts[0].Values[0] != "0" || facts[0].Provider != "reviewed" {
		t.Fatalf("unexpected evidence: %+v", facts)
	}
	if strings.Contains(response.Body.String(), "Hidden") || strings.Contains(response.Body.String(), "How many") {
		t.Fatalf("returned unrelated data: %s", response.Body)
	}
}

func TestAnalyzeRejectsUnboundedAndAmbiguousRequests(t *testing.T) {
	handler := NewHandler(analysisCatalog{})
	const id = "10000000-0000-4000-8000-000000000001"
	for _, body := range []string{
		`{"question":"Year?","animeIds":["` + id + `","` + id + `"]}`,
		`{"question":"Year?","animeIds":["bad"]}`,
		`{"question":"Year?","animeIds":["` + id + `"],"sql":"select 1"}`,
		`{"question":"` + strings.Repeat("x", 4096) + `","animeIds":["` + id + `"]}`,
	} {
		response := httptest.NewRecorder()
		handler.Analyze(response, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", strings.NewReader(body)))
		if response.Code != 400 {
			t.Fatalf("accepted invalid request: %d %s", response.Code, response.Body)
		}
	}
}

func TestAnalyzeAssistedRejectsUnknownKeys(t *testing.T) {
	handler := NewHandler(analysisCatalog{})
	for _, tc := range []struct {
		fields []string
		status int
	}{
		{[]string{"episodeCount"}, 200},
		{[]string{"continuity"}, 200},
		{[]string{"staffCredits"}, 200},
		{[]string{"installment"}, 200},
		{[]string{"characterCredits"}, 502},
		{[]string{"nativeTitle", "season", "demographics"}, 200},
		{[]string{"episodeCount", "episodeCount"}, 502},
		{[]string{"synopsis"}, 502},
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog/assisted",
			strings.NewReader(`{"question":"How long?","animeIds":["10000000-0000-4000-8000-000000000001"]}`))
		handler.AnalyzeWithSelector(response, request, func(_ context.Context, question string, allowed []string) ([]string, string, error) {
			if question != "How long?" || len(allowed) != 15 {
				t.Fatalf("unexpected provider input: %q %v", question, allowed)
			}
			return tc.fields, "synthetic-1", nil
		})
		if response.Code != tc.status || strings.Contains(response.Body.String(), "Hidden") {
			t.Fatalf("unexpected response: %d %s", response.Code, response.Body)
		}
	}
}

func TestAnalysisComparisonsRequireKnownValues(t *testing.T) {
	titles := []catalogAnalysisTitle{
		{AnimeID: "a", Evidence: []catalogAnalysisFact{
			{Field: "releaseYear", Values: []string{}},
			{Field: "episodeCount", Values: []string{"0"}},
		}},
		{AnimeID: "b", Evidence: []catalogAnalysisFact{
			{Field: "releaseYear", Values: []string{"2024"}},
			{Field: "episodeCount", Values: []string{"12"}},
		}},
	}
	got := compareAnalysisFacts(titles)
	if len(got) != 1 || got[0].Field != "episodeCount" || got[0].Difference != -12 ||
		len(got[0].AnimeIDs) != 2 || got[0].AnimeIDs[0] != "a" || got[0].AnimeIDs[1] != "b" {
		t.Fatalf("comparisons: %+v", got)
	}
}

func TestAnalysisSharedLabelsRequireEvidenceForBothTitles(t *testing.T) {
	items := []catalogAnalysisTitle{
		{Evidence: []catalogAnalysisFact{
			{Field: "genres", Values: []string{"Adventure", "Adventure", "Drama"}, Truncated: true},
			{Field: "studios", Values: []string{"Synthetic studio"}},
			{Field: "status", Values: []string{"FINISHED"}},
		}},
		{Evidence: []catalogAnalysisFact{
			{Field: "genres", Values: []string{"adventure", "Comedy"}},
			{Field: "studios", Values: []string{}},
			{Field: "status", Values: []string{"FINISHED"}},
		}},
	}
	got := sharedAnalysisEvidence(items)
	if len(got) != 1 || got[0].Field != "genres" || len(got[0].Values) != 1 || got[0].Values[0] != "Adventure" {
		t.Fatalf("shared labels: %+v", got)
	}
	if got := sharedAnalysisEvidence(items[:1]); len(got) != 0 {
		t.Fatalf("a single title cannot share labels: %+v", got)
	}
}

func TestAnalyzeAdditionalTopicsPreserveFieldProvenance(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog",
		strings.NewReader(`{"question":"What native title, release quarter and demographic are recorded?","animeIds":["10000000-0000-4000-8000-000000000001"]}`))
	response := httptest.NewRecorder()
	NewHandler(analysisCatalog{}).Analyze(response, request)
	var payload struct {
		TopicMatched bool
		Items        []catalogAnalysisTitle
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &payload) != nil || !payload.TopicMatched || len(payload.Items) != 1 {
		t.Fatalf("response: %d %s", response.Code, response.Body)
	}
	facts := map[string]catalogAnalysisFact{}
	for _, fact := range payload.Items[0].Evidence {
		facts[fact.Field] = fact
	}
	for key, expected := range map[string][2]string{
		"nativeTitle":  {"Synthetic native", "base"},
		"season":       {"SPRING", "reviewed-season"},
		"demographics": {"Synthetic demographic", "base"},
	} {
		got := facts[key]
		if len(got.Values) != 1 || got.Values[0] != expected[0] || got.Provider != expected[1] {
			t.Errorf("%s: unexpected evidence %+v", key, got)
		}
	}
	if strings.Contains(response.Body.String(), "Hidden") {
		t.Fatal("additional topics exposed hidden evidence")
	}
}

func TestAnalysisSeparatesConfirmedReleasesFromUpcomingSchedules(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	details := store.CatalogDetails{Episodes: []store.CatalogEpisode{
		{Number: 1, Track: "SUB", ReleasedAt: &past, Provider: "synthetic-release"},
		{Number: 2, Track: "SUB", ScheduledAt: &past, Provider: "synthetic-expired"},
		{Number: 2, Track: "DUB", ScheduledAt: &future, Provider: "synthetic-schedule"},
		{Number: 3, Track: "SUB", ReleasedAt: &future, Provider: "synthetic-invalid"},
	}}
	released := projectAnalysisFact(details, "confirmedReleases", now, analysisReleaseScope{})
	if len(released.EpisodeFacts) != 1 || released.EpisodeFacts[0].Provider != "synthetic-release" || !released.EpisodeFacts[0].Time.Equal(past) {
		t.Fatalf("release evidence: %+v", released)
	}
	scheduled := projectAnalysisFact(details, "upcomingSchedule", now, analysisReleaseScope{})
	if len(scheduled.EpisodeFacts) != 1 || scheduled.EpisodeFacts[0].Track != "DUB" || !scheduled.EpisodeFacts[0].Time.Equal(future) {
		t.Fatalf("schedule evidence: %+v", scheduled)
	}
	for i := 1; i <= 22; i++ {
		at := now.Add(time.Duration(i) * time.Minute)
		details.Episodes = append(details.Episodes, store.CatalogEpisode{Number: i + 3, Track: "SUB", ScheduledAt: &at})
	}
	scheduled = projectAnalysisFact(details, "upcomingSchedule", now, analysisReleaseScope{})
	if !scheduled.Truncated || len(scheduled.EpisodeFacts) != 20 || scheduled.EpisodeFacts[0].Number != 4 || scheduled.EpisodeFacts[19].Number != 23 {
		t.Fatalf("schedule evidence was not bounded in timestamp order: %+v", scheduled)
	}
}

func TestAnalysisProjectsDateOnlyReleasesWithoutATrack(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	const reference = "https://example.test/release"
	date := store.CatalogConfirmedEpisodeDate{Number: 2, Date: "2026-01-01", Reference: reference}
	details := store.CatalogDetails{ConfirmedEpisodeDates: []store.CatalogConfirmedEpisodeDate{
		{Number: 1, Date: "2025-12-31", Reference: reference},
		date,
		{Number: 3, Date: "2026-01-02", Reference: reference},
	}}
	confirmed := projectAnalysisFact(details, "confirmedReleases", now, analysisReleaseScope{})
	if len(confirmed.ConfirmedEpisodeDates) != 2 || confirmed.ConfirmedEpisodeDates[0] != date || len(confirmed.EpisodeFacts) != 0 {
		t.Fatalf("unexpected calendar evidence: %+v", confirmed)
	}
	number := 2
	scoped := projectAnalysisFact(details, "confirmedReleases", now, analysisReleaseScope{EpisodeNumber: &number})
	if len(scoped.ConfirmedEpisodeDates) != 1 || scoped.ConfirmedEpisodeDates[0] != date {
		t.Fatalf("episode scope dropped calendar evidence: %+v", scoped)
	}
	for _, track := range []string{"SUB", "UNKNOWN"} {
		scoped = projectAnalysisFact(details, "confirmedReleases", now, analysisReleaseScope{Track: track})
		if len(scoped.ConfirmedEpisodeDates) != 0 {
			t.Fatalf("calendar evidence satisfied track %s: %+v", track, scoped)
		}
	}
	scheduled := projectAnalysisFact(details, "upcomingSchedule", now, analysisReleaseScope{})
	if len(scheduled.ConfirmedEpisodeDates) != 0 {
		t.Fatalf("calendar evidence was reported as a schedule: %+v", scheduled)
	}
}

type continuityAnalysisCatalog struct{ analysisCatalog }

func (continuityAnalysisCatalog) CatalogContinuity(_ context.Context, root string) (store.Continuity, bool, error) {
	return store.Continuity{RootID: root, Truncated: true,
		Nodes: []store.ContinuityNode{{ID: "prior", Title: "Earlier title"}, {ID: "later", Title: "Later title"}, {ID: "indirect", Title: "Indirect title"}},
		Edges: []store.ContinuityEdge{
			{FromID: "prior", ToID: root, Providers: []string{"synthetic-review"}},
			{FromID: root, ToID: "later"},
			{FromID: "later", ToID: "indirect"},
		},
	}, true, nil
}

func TestAnalyzeContinuityReturnsDirectAttributedEdges(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog",
		strings.NewReader(`{"question":"Which prequels and sequels are recorded?","animeIds":["10000000-0000-4000-8000-000000000001"]}`))
	response := httptest.NewRecorder()
	NewHandler(continuityAnalysisCatalog{}).Analyze(response, request)
	var payload struct {
		TopicMatched bool
		Items        []catalogAnalysisTitle
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &payload) != nil || !payload.TopicMatched || len(payload.Items) != 1 {
		t.Fatalf("response: %d %s", response.Code, response.Body)
	}
	facts := payload.Items[0].Evidence
	if len(facts) != 1 || facts[0].Field != "continuity" || !facts[0].Truncated || len(facts[0].ContinuityFacts) != 2 {
		t.Fatalf("facts: %+v", facts)
	}
	prior, later := facts[0].ContinuityFacts[0], facts[0].ContinuityFacts[1]
	if prior.AnimeID != "prior" || prior.Title != "Earlier title" || prior.Relation != "PREQUEL" ||
		len(prior.Providers) != 1 || prior.Providers[0] != "synthetic-review" ||
		later.AnimeID != "later" || later.Relation != "SEQUEL" || len(later.Providers) != 0 {
		t.Fatalf("relations: %+v", facts[0].ContinuityFacts)
	}
}

type scopedReleaseCatalog struct{ analysisCatalog }

func (c scopedReleaseCatalog) CatalogDetails(ctx context.Context, id string) (store.CatalogDetails, bool, error) {
	details, found, err := c.analysisCatalog.CatalogDetails(ctx, id)
	past := time.Now().Add(-time.Hour)
	future := past.Add(2 * time.Hour)
	details.Episodes = []store.CatalogEpisode{
		{Number: 7, Track: "SUB", ReleasedAt: &past, Provider: "synthetic-confirmed"},
		{Number: 7, Track: "DUB", ScheduledAt: &future, Provider: "synthetic-future"},
	}
	for i := 8; i < 40; i++ {
		recent := past.Add(time.Duration(i) * time.Second)
		details.Episodes = append(details.Episodes, store.CatalogEpisode{Number: i, Track: "SUB", ReleasedAt: &recent})
	}
	return details, found, err
}

func TestAnalysisScopesReleaseEvidenceBeforeLimiting(t *testing.T) {
	handler := NewHandler(scopedReleaseCatalog{})
	const anime = `"animeIds":["10000000-0000-4000-8000-000000000001"]`
	call := func(query string, status int, selector CatalogFieldSelector) []catalogAnalysisFact {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", strings.NewReader(query))
		response := httptest.NewRecorder()
		handler.AnalyzeWithSelector(response, request, selector)
		if response.Code != status {
			t.Fatalf("status=%d want=%d: %s", response.Code, status, response.Body)
		}
		if status != 200 {
			return nil
		}
		var report struct{ Items []catalogAnalysisTitle }
		if json.Unmarshal(response.Body.Bytes(), &report) != nil || len(report.Items) != 1 {
			t.Fatalf("invalid response: %s", response.Body)
		}
		return report.Items[0].Evidence
	}
	facts := call(`{"question":"Which releases are confirmed?",`+anime+`,"releaseScope":{"episodeNumber":7,"track":"SUB"}}`, 200, nil)
	if len(facts) != 1 || facts[0].Truncated || len(facts[0].EpisodeFacts) != 1 ||
		facts[0].EpisodeFacts[0].Number != 7 || facts[0].EpisodeFacts[0].Provider != "synthetic-confirmed" {
		t.Fatalf("scoped confirmed release: %+v", facts)
	}
	facts = call(`{"question":"What date is recorded?",`+anime+`,"releaseScope":{"track":"DUB"}}`, 200,
		func(_ context.Context, question string, allowed []string) ([]string, string, error) {
			if question != "What date is recorded?" || len(allowed) != 2 ||
				allowed[0] != "confirmedReleases" || allowed[1] != "upcomingSchedule" {
				t.Fatalf("selector input: %q %v", question, allowed)
			}
			return []string{"upcomingSchedule"}, "synthetic-model", nil
		})
	if len(facts) != 1 || len(facts[0].EpisodeFacts) != 1 || facts[0].EpisodeFacts[0].Provider != "synthetic-future" {
		t.Fatalf("scoped upcoming release: %+v", facts)
	}
	for _, invalid := range []string{`{}`, `{"track":"ALL"}`, `{"episodeNumber":0}`, `{"episodeNumber":100001}`, `{"track":"SUB","owner":"invalid"}`} {
		call(`{"question":"Release evidence",`+anime+`,"releaseScope":`+invalid+`}`, 400, nil)
	}
}

func TestAnalyzeStaffEvidenceIsAttributedAndBounded(t *testing.T) {
	handler := NewHandler(analysisCatalog{})
	response := httptest.NewRecorder()
	handler.Analyze(response, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog",
		strings.NewReader(`{"question":"Who directed this?","animeIds":["10000000-0000-4000-8000-000000000001"]}`)))
	var payload struct{ Items []catalogAnalysisTitle }
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &payload) != nil ||
		len(payload.Items) != 1 || len(payload.Items[0].Evidence) != 1 {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body)
	}
	fact := payload.Items[0].Evidence[0]
	if fact.Field != "staffCredits" || fact.Provider != "base" || len(fact.StaffCredits) != 1 ||
		fact.StaffCredits[0] != (store.CatalogCredit{Name: "Synthetic staff", Role: "Director"}) ||
		strings.Contains(response.Body.String(), "characterCredits") {
		t.Fatalf("unexpected staff evidence: %s", response.Body)
	}
	now := time.Now().UTC()
	fact = projectAnalysisFact(store.CatalogDetails{
		StaffCredits: make([]store.CatalogCredit, 21), Provider: "synthetic", ObservedAt: &now,
	}, "staffCredits", now, analysisReleaseScope{})
	if len(fact.StaffCredits) != 20 || !fact.Truncated || fact.ObservedAt == nil || !fact.ObservedAt.Equal(now) {
		t.Fatalf("credit limit or attribution missing: %+v", fact)
	}
}

func TestAnalysisInstallmentUsesPrimaryNumberingIndependentlyOfQuarter(t *testing.T) {
	fields, matched := selectAnalysisFields("Which season is this?", false)
	if !matched || strings.Join(fields, ",") != "season,installment" {
		t.Fatalf("ambiguous season topic lost available meanings: %v", fields)
	}
	now := time.Now().UTC()
	details := store.CatalogDetails{
		Anime: store.Anime{Season: "FALL"}, SeasonNumber: 3, PartNumber: 2,
		Provider: "primary", ObservedAt: &now,
		FieldSources: []store.CatalogFieldSource{{Field: "season", Provider: "reviewed-quarter"}},
	}
	quarter := projectAnalysisFact(details, "season", now, analysisReleaseScope{})
	installment := projectAnalysisFact(details, "installment", now, analysisReleaseScope{})
	if len(quarter.Values) != 1 || quarter.Values[0] != "FALL" || quarter.Provider != "reviewed-quarter" {
		t.Fatalf("unexpected airing quarter: %+v", quarter)
	}
	if installment.Installment == nil || *installment.Installment != (analysisInstallment{SeasonNumber: 3, PartNumber: 2}) ||
		installment.Provider != "primary" || installment.ObservedAt == nil || !installment.ObservedAt.Equal(now) {
		t.Fatalf("unexpected installment evidence: %+v", installment)
	}
	details.SeasonNumber = 0
	unknown := projectAnalysisFact(details, "installment", now, analysisReleaseScope{})
	if unknown.Installment != nil || unknown.Provider != "" || len(unknown.Values) != 0 {
		t.Fatalf("unanchored part or attribution returned: %+v", unknown)
	}
}

func TestAnalyzeDirectTopicsValidateBeforeProviderSelection(t *testing.T) {
	handler := NewHandler(analysisCatalog{})
	const id = "10000000-0000-4000-8000-000000000001"
	for _, fixture := range []struct {
		body     string
		status   int
		assisted bool
	}{
		{`"topics":["season","episodeCount"]`, 200, false},
		{`"topics":["confirmedReleases"],"releaseScope":{"episodeNumber":2}`, 200, false},
		{`"topics":["episodeCount"],"releaseScope":{"episodeNumber":2}`, 400, false},
		{`"topics":["episodeCount"],"question":"How many?"`, 400, false},
		{`"topics":["episodeCount","episodeCount"]`, 400, false},
		{`"topics":["mediaType","releaseYear","episodeCount","status","genres"]`, 400, false},
		{`"topics":[]`, 400, false},
		{`"topics":["characterCredits"]`, 400, false},
		{`"topics":["episodeCount"]`, 400, true},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog",
			strings.NewReader(`{"animeIds":["`+id+`"],`+fixture.body+`}`))
		response := httptest.NewRecorder()
		if fixture.assisted {
			handler.AnalyzeWithSelector(response, req, func(context.Context, string, []string) ([]string, string, error) {
				t.Fatal("direct topics called the model")
				return nil, "", nil
			})
		} else {
			handler.Analyze(response, req)
		}
		if response.Code != fixture.status {
			t.Fatalf("%s: %d %s", fixture.body, response.Code, response.Body)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog",
		strings.NewReader(`{"animeIds":["`+id+`"],"topics":["season","episodeCount"]}`))
	response := httptest.NewRecorder()
	handler.Analyze(response, req)
	var payload struct {
		TopicMatched bool
		Items        []catalogAnalysisTitle
	}
	if json.Unmarshal(response.Body.Bytes(), &payload) != nil || !payload.TopicMatched || len(payload.Items) != 1 {
		t.Fatalf("unexpected direct response: %s", response.Body)
	}
	facts := payload.Items[0].Evidence
	if len(facts) != 2 || facts[0].Field != "episodeCount" || facts[1].Field != "season" {
		t.Fatalf("unexpected direct evidence: %+v", facts)
	}
}

func TestAnalysisSelectsExplicitRequestsInContext(t *testing.T) {
	episode := 4
	for _, test := range []struct {
		question string
		scope    analysisReleaseScope
		topics   string
	}{
		{question: "Which kind of anime is this and what year did it start?", topics: "mediaType,releaseYear"},
		{question: "Is this a feature film or an OVA?", topics: "mediaType"},
		{question: "Which reviewed features does this feature film have?", topics: "mediaType,curatedFeatures"},
		{question: "Which direct follow-ups are recorded?", topics: "continuity"},
		{question: "Can you find the original language title of this film?", topics: "nativeTitle"},
		{question: "What studio animated the movie?", topics: "studios"},
		{question: "What format and studio are recorded?", topics: "mediaType,studios"},
		{question: "In what season of the year did this premiere?", topics: "season"},
		{question: "Which year and season of the year are recorded?", topics: "releaseYear,season"},
		{question: "What date is confirmed for those episodes?", topics: "confirmedReleases"},
		{question: "Which episodes have confirmed dates?", topics: "confirmedReleases"},
		{question: "What are the confirmed days and the episode total?", topics: "episodeCount,confirmedReleases"},
		{question: "When will the episode air?", scope: analysisReleaseScope{EpisodeNumber: &episode}, topics: "upcomingSchedule"},
		{question: "Is there another airing planned for this track?", scope: analysisReleaseScope{Track: "DUB"}, topics: "upcomingSchedule"},
		{question: "Which day did the episodes come out?", topics: "confirmedReleases"},
		{question: "What year and day was this released?", topics: "releaseYear,confirmedReleases"},
		{question: "How do you classify this anime and when did it premiere?", topics: "mediaType,releaseYear"},
		{question: "How do you classify the genres of this anime?", topics: "genres"},
		{question: "Which episode is the most heartbreaking?"},
		{question: "How many episodes are there and which is the most heartbreaking?", topics: "episodeCount"},
		{question: "How many episodes are there and what date is confirmed?", topics: "episodeCount,confirmedReleases"},
		{question: "When did this episode release?", scope: analysisReleaseScope{EpisodeNumber: &episode, Track: "SUB"}, topics: "confirmedReleases"},
		{question: "What is the planned air date?", scope: analysisReleaseScope{Track: "DUB"}, topics: "upcomingSchedule"},
		{question: "When did the episode become available?", scope: analysisReleaseScope{EpisodeNumber: &episode}, topics: "confirmedReleases"},
		{question: "When will the episode become available?", scope: analysisReleaseScope{EpisodeNumber: &episode}, topics: "upcomingSchedule"},
		{question: "When will the episode release?", scope: analysisReleaseScope{EpisodeNumber: &episode}, topics: "upcomingSchedule"},
		{question: "When was it released and what air date was planned?", scope: analysisReleaseScope{Track: "SUB"}, topics: "confirmedReleases,upcomingSchedule"},
		{question: "What does this movie cost to rent?"},
		{question: "Which episode has the best ending?"},
	} {
		got, matched := selectScopedAnalysisFields(test.question, test.scope, allowedAnalysisFields(test.scope))
		if matched != (test.topics != "") || (matched && strings.Join(got, ",") != test.topics) {
			t.Errorf("%q: got %v (matched %t), expected %q", test.question, got, matched, test.topics)
		}
	}
}

func TestAiredEpisodeQuantityDoesNotSubstituteTheTotal(t *testing.T) {
	handler := NewHandler(scopedReleaseCatalog{})
	const episode7Sub = `,"releaseScope":{"episodeNumber":7,"track":"SUB"}`
	for _, tc := range []struct {
		question string
		scope    string
		match    bool
		exact    []string
	}{
		{question: "How many episodes have aired so far?"},
		{question: "How many episodes have been released?"},
		{question: "How many episodes are left this season?"},
		{question: "How many episodes are still to air?"},
		{question: "The number of unaired episodes?"},
		{question: "The number of aired episodes?", scope: episode7Sub, exact: []string{"confirmedReleases", "upcomingSchedule"}},
		{question: "تا الان چند قسمت پخش شده؟", scope: episode7Sub, exact: []string{"confirmedReleases", "upcomingSchedule"}},
		{question: "How many episodes have aired and when did this episode release?", scope: episode7Sub, match: true, exact: []string{"confirmedReleases"}},
		{question: "Which studio made it and how many episodes have been released?", match: true, exact: []string{"studios"}},
		{question: "How many episodes have aired, and what is the overall episode count?", match: true, exact: []string{"episodeCount"}},
		{question: "How many episodes does it have?", match: true, exact: []string{"episodeCount"}},
	} {
		t.Run(tc.question, func(t *testing.T) {
			body, err := json.Marshal(tc.question)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", strings.NewReader(`{"question":`+string(body)+`,"animeIds":["10000000-0000-4000-8000-000000000001"]`+tc.scope+`}`))
			rec := httptest.NewRecorder()
			handler.Analyze(rec, req)
			var result struct {
				TopicMatched bool
				Items        []catalogAnalysisTitle
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.TopicMatched != tc.match || len(result.Items) != 1 {
				t.Fatalf("want matched=%v, got %d %s", tc.match, rec.Code, rec.Body.String())
			}
			var fields []string
			for _, fact := range result.Items[0].Evidence {
				fields = append(fields, fact.Field)
			}
			if tc.scope != "" {
				facts := result.Items[0].Evidence
				if len(facts) == 0 || len(facts[0].EpisodeFacts) != 1 || facts[0].EpisodeFacts[0].Number != 7 ||
					facts[0].EpisodeFacts[0].Provider != "synthetic-confirmed" ||
					(len(facts) > 1 && len(facts[1].EpisodeFacts) != 0) {
					t.Fatalf("release fallback escaped the exact episode/SUB scope: %+v", facts)
				}
			}
			if tc.exact != nil {
				if !slices.Equal(fields, tc.exact) {
					t.Fatalf("expected %v, got %v", tc.exact, fields)
				}
			} else if len(fields) == 0 || slices.Contains(fields, "episodeCount") {
				t.Fatalf("count confused with total: %v", fields)
			}
		})
	}
}
