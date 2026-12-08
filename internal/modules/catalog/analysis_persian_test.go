package catalog

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestPersianAnalysisSelectsOnlyExplicitCatalogTopics(t *testing.T) {
	for _, tt := range []struct {
		question string
		want     []string
	}{
		{"تعداد کل قسمت‌های این انیمه چقدره؟", []string{"episodeCount"}},
		{"کلاً چند اپیزود دارد؟", []string{"episodeCount"}},
		{"این انیمه چندتا قسمت داره؟", []string{"episodeCount"}},
		{"چند تا اپیزود داره و وضعیت پخشش چیه؟", []string{"episodeCount", "status"}},
		{"این انیمه فیلمه یا سریاله؟", []string{"mediaType"}},
		{"این انیمه مال کدوم ساله؟", []string{"releaseYear"}},
		{"پخشش هنوز ادامه داره؟", []string{"status"}},
		{"قسمت بعدی کی میاد؟", []string{"upcomingSchedule"}},
		{"تا الان چند قسمت پخش شده؟", nil},
		{"تعداد قسمت‌های منتشرشده چقدره؟", nil},
		{"این فصل تا حالا چند اپیزود اومده؟", nil},
		{"چند تا قسمت باقی مونده؟", nil},
		{"تا امروز چندتا قسمت پخش شده؟", nil},
		{"تا الان چند قسمت پخش شده و کدوم استودیو ساختش؟", []string{"studios"}},
		{"این انیمه چه سالی پخش شد و چند قسمت داره؟", []string{"releaseYear", "episodeCount"}},
		{"تعداد کل قسمت‌ها و برنامه پخش بعدی رو بگو.", []string{"episodeCount", "upcomingSchedule"}},
		{"این انیمه چه سالی پخش شد و کدوم استودیو ساختش؟", []string{"releaseYear", "studios"}},
		{"اسمِ اصلیِ اين اثر چيه؟", []string{"nativeTitle"}},
		{"نام بومی انیمه چیه؟", []string{"nativeTitle"}},
		{"اسمِ اصلیِ ژاپنيِ اثر چيه؟", nil},
		{"عنوان اصلی ژاپنی این اثر چیه؟", nil},
		{"ژانرش چیه؟", []string{"genres"}},
		{"نويسنده و كارگردان اين اثر كيان؟", []string{"staffCredits"}},
		{"این اثر پیش‌درآمد یا دنبالهٔ مستقیم داره؟", []string{"continuity"}},
		{"از نظر مخاطب هدف، برای کدوم گروهه؟", []string{"demographics"}},
		{"فیلمه یا سریال تلویزیونی؟", []string{"mediaType"}},
		{"وضعیت فعلی پخشش چیه؟", []string{"status"}},
		{"در کدوم فصل سال پخش شد؟", []string{"season"}},
		{"شمارهٔ فصل و بخش این عنوان چنده؟", []string{"installment"}},
		{"کدوم ویژگی‌های بررسی‌شده ثبت شدن؟", []string{"curatedFeatures"}},
		{"قسمت بعدی کِی پخش می‌شه؟", []string{"upcomingSchedule"}},
		{"تاریخ تأییدشدهٔ انتشار قسمت ۳ چیه؟", []string{"confirmedReleases"}},
		{"قسمت ۳ کی منتشر شد؟", []string{"confirmedReleases"}},
		{"تاریخ انتشار تأیید شده و برنامه پخش بعدی رو بگو.", []string{"confirmedReleases", "upcomingSchedule"}},
		{"از کجا می‌تونم این سریال رو رایگان ببینم؟", nil},
		{"رتبه‌بندی سنی این انیمه چیه؟", nil},
		{"دوبلور شخصیت اصلی کی بود؟", nil},
		{"چرا تو قسمت بعدی این اتفاق افتاد؟", nil},
		{"آیا آخر داستان پیش‌درآمد رو لو می‌ده؟", nil},
		{"هزینه اجاره نسخه دوبله چقدره؟", nil},
		{"تصویر این سریال رو از کجا دانلود کنم؟", nil},
	} {
		t.Run(tt.question, func(t *testing.T) {
			got, matched := selectAnalysisFields(tt.question, false)
			if matched != (len(tt.want) != 0) || (matched && !slices.Equal(got, tt.want)) {
				t.Fatalf("got %v, matched=%v; want %v", got, matched, tt.want)
			}
		})
	}
}

func TestAnalyzePersianQuestionReturnsSourcedEvidenceNotQuestionOrProse(t *testing.T) {
	const question = "این انیمه کلاً چند قسمت داره؟"
	handler := NewHandler(analysisCatalog{})
	response := httptest.NewRecorder()
	handler.Analyze(response, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog",
		strings.NewReader(`{"question":"`+question+`","animeIds":["10000000-0000-4000-8000-000000000001"]}`)))
	var payload struct {
		Engine       string
		TopicMatched bool
		Items        []catalogAnalysisTitle
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &payload) != nil ||
		!payload.TopicMatched || payload.Engine != "catalog-facts-v1" || len(payload.Items) != 1 {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body)
	}
	facts := payload.Items[0].Evidence
	if len(facts) != 1 || facts[0].Field != "episodeCount" || !slices.Equal(facts[0].Values, []string{"0"}) ||
		facts[0].Provider != "reviewed" || strings.Contains(response.Body.String(), "Hidden") ||
		strings.Contains(response.Body.String(), question) {
		t.Fatalf("unexpected facts: %+v", facts)
	}
}

func TestAnalyzePersianReleaseQuestionPreservesEpisodeAndTrack(t *testing.T) {
	handler := NewHandler(scopedReleaseCatalog{})
	for _, tt := range []struct {
		question, track, field, provider string
	}{
		{"قسمت انتخاب شده کی منتشر شد؟", "SUB", "confirmedReleases", "synthetic-confirmed"},
		{"قسمت انتخاب شده چه زمانی پخش می‌شود؟", "DUB", "upcomingSchedule", "synthetic-future"},
	} {
		response := httptest.NewRecorder()
		body := `{"question":"` + tt.question + `","animeIds":["10000000-0000-4000-8000-000000000001"],"releaseScope":{"episodeNumber":7,"track":"` + tt.track + `"}}`
		handler.Analyze(response, httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog", strings.NewReader(body)))
		var payload struct{ Items []catalogAnalysisTitle }
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &payload) != nil || len(payload.Items) != 1 {
			t.Fatalf("unexpected response: %d %s", response.Code, response.Body)
		}
		facts := payload.Items[0].Evidence
		if len(facts) != 1 || facts[0].Field != tt.field || len(facts[0].EpisodeFacts) != 1 ||
			facts[0].EpisodeFacts[0].Number != 7 || facts[0].EpisodeFacts[0].Track != tt.track ||
			facts[0].EpisodeFacts[0].Provider != tt.provider {
			t.Fatalf("unexpected scoped facts: %+v", facts)
		}
	}
}

func TestPersianAiredCountDoesNotPresentTitleTotal(t *testing.T) {
	handler := NewHandler(analysisCatalog{})
	for _, question := range []string{
		"تا الان چند قسمت پخش شده؟",
		"تعداد کل قسمت‌های منتشرشده چقدره؟",
		"چند قسمت از این فصل باقی مونده؟",
	} {
		t.Run(question, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/analysis/catalog",
				strings.NewReader(`{"question":"`+question+`","animeIds":["10000000-0000-4000-8000-000000000001"]}`))
			response := httptest.NewRecorder()
			handler.Analyze(response, req)
			var payload struct {
				TopicMatched bool
				Items        []catalogAnalysisTitle
			}
			if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &payload) != nil ||
				payload.TopicMatched || len(payload.Items) != 1 || len(payload.Items[0].Evidence) == 0 {
				t.Fatalf("expected a safe unmatched response: %d %s", response.Code, response.Body)
			}
			for _, fact := range payload.Items[0].Evidence {
				if fact.Field == "episodeCount" {
					t.Fatalf("title-wide total could be read as an aired or remaining count: %+v", fact)
				}
			}
		})
	}
}
