package madb

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

const sample = `{
  "@context": {},
  "@graph": [
    {"@id":"https://mediaarts-db.artmuseums.go.jp/id/C101","@type":"class:AnimationTVRegularSeries",
      "rdfs:label":"  合成シーズン 1  ","schema:startDate":"2017-01-08","schema:datePublished":"2017-01-07",
      "schema:numberOfEpisodes":"13","schema:description":"omit this raw description",
      "schema:startTime":"24:00:00","schema:actor":"omit this credit"},
    {"@id":"https://mediaarts-db.artmuseums.go.jp/id/C102","@type":"class:AnimationTVRegularSeries",
      "rdfs:label":"Synthetic conflicting dates","schema:startDate":"2018-01-01","schema:datePublished":"2017-12-31"},
    {"@id":"https://mediaarts-db.artmuseums.go.jp/id/C103","@type":"class:AnimationTVRegularSeries",
      "rdfs:label":"Synthetic unrequested title"}
  ]
}`

func makeArchive(t *testing.T, name, content string, extra bool) ([]byte, string) {
	t.Helper()
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	f, err := z.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if extra {
		if _, err := z.Create("unexpected"); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data.Bytes())
	return data.Bytes(), hex.EncodeToString(digest[:])
}

func TestOfflineProjectionKeepsOnlySelectedReviewFacts(t *testing.T) {
	data, expected := makeArchive(t, archiveName, sample, false)
	at := time.Date(2026, 12, 8, 21, 40, 0, 0, time.UTC)
	s, err := convertArchive(bytes.NewReader(data), int64(len(data)), expected, []string{"C102", "C101"}, at, at)
	if err != nil || s.Provider != "madb-offline-review" || len(s.Titles) != 2 || !s.ObservedAt.Equal(at) {
		t.Fatalf("conversion: %+v %v", s, err)
	}
	first, second := s.Titles[0], s.Titles[1]
	if first.ExternalID != "C102" || first.ReleaseYear != 0 || second.ExternalID != "C101" ||
		second.ReleaseYear != 2017 || second.Title != "合成シーズン 1" {
		t.Fatalf("unexpected projection: %+v", s.Titles)
	}
	for _, title := range s.Titles {
		if title.MediaType != "UNKNOWN" || title.Status != "UNKNOWN" || title.EpisodeCount != nil ||
			len(title.Episodes) > 0 || len(title.ConfirmedEpisodeDates) > 0 || title.Synopsis != "" ||
			len(title.StaffCredits) > 0 || len(title.Relations) > 0 {
			t.Fatalf("archive derived unsupported metadata: %+v", title)
		}
	}
	body, err := json.Marshal(s)
	if err != nil || strings.Contains(string(body), "24:00") || strings.Contains(string(body), "C103") ||
		strings.Contains(string(body), "omit this") {
		t.Fatalf("projection leaked skipped archive data: %s %v", body, err)
	}
}

func TestOfflineProjectionRejectsUnresolvedScopeOrArchive(t *testing.T) {
	at := time.Date(2026, 12, 8, 21, 40, 0, 0, time.UTC)
	data, expected := makeArchive(t, archiveName, sample, false)
	for _, ids := range [][]string{nil, {"C101", "C101"}, {"C101", "C999"}, {"M101"}, {"https://example.test/C101"}} {
		s, err := convertArchive(bytes.NewReader(data), int64(len(data)), expected, ids, at, at)
		if !errors.Is(err, ErrScope) || len(s.Titles) != 0 {
			t.Fatalf("scope %v: %+v %v", ids, s, err)
		}
	}
	if _, err := ConvertPinnedArchive(bytes.NewReader(data), int64(len(data)), []string{"C101"}, at, at); !errors.Is(err, ErrArchive) {
		t.Fatalf("synthetic archive bypassed the production pin: %v", err)
	}
	for _, tc := range []struct {
		name, body string
		extra      bool
		want       error
	}{
		{"wrong.json", sample, false, ErrArchive},
		{archiveName, sample, true, ErrArchive},
		{archiveName, sample + `{}`, false, ErrArchive},
		{archiveName, `{"@graph": [], "@graph": []}`, false, ErrArchive},
		{archiveName, strings.Replace(sample, "/C103", "/C101", 1), false, ErrScope},
		{archiveName, strings.Replace(sample, "class:AnimationTVRegularSeries", "class:AnimationTVProgram", 1), false, ErrScope},
	} {
		z, pin := makeArchive(t, tc.name, tc.body, tc.extra)
		if out, err := convertArchive(bytes.NewReader(z), int64(len(z)), pin, []string{"C101"}, at, at); !errors.Is(err, tc.want) || len(out.Titles) != 0 {
			t.Fatalf("archive %s returned %+v %v; want %v", tc.name, out, err, tc.want)
		}
	}
	if _, err := convertArchive(bytes.NewReader(data), int64(len(data)), expected, []string{"C101"}, at.Add(time.Hour), at); !errors.Is(err, ErrScope) {
		t.Fatalf("future observation time accepted: %v", err)
	}
}

func TestAgreedYearRemainsUnjudgedOnMalformedOrAncientDate(t *testing.T) {
	for _, raw := range []string{`"2018"`, `["2018-01-01"]`, `"2018-02-31"`, `"1899-12-31"`} {
		if got := agreedYear(json.RawMessage(raw), json.RawMessage(`"2018-01-01"`)); got != 0 {
			t.Fatalf("unusable date %s asserted %d", raw, got)
		}
	}
}
