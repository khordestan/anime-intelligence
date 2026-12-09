package madb

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

func TestEpisodeAuditKeepsArchiveDeclarationsOutOfCatalog(t *testing.T) {
	source := strings.Replace(sample, `"rdfs:label":"Synthetic unrequested title"`, `"rdfs:label":"Synthetic reviewed title","schema:numberOfEpisodes":["13"]`, 1)
	source = strings.Replace(source, `"rdfs:label":"Synthetic conflicting dates"`, `"rdfs:label":"Synthetic conflicting dates","ma:numberOfPrograms":"12"`, 1)
	data, pin := makeArchive(t, archiveName, source, false)
	at := time.Date(2026, 12, 9, 4, 14, 0, 0, time.UTC)
	twelve, thirteen := 12, 13
	reference := feed.Snapshot{
		Version: 1, Provider: "synthetic-crosswalk", ObservedAt: at,
		Titles: []feed.Title{
			{ExternalID: "C102", Title: "Reviewed Missing", MediaType: "TV", Status: "UNKNOWN", EpisodeCount: &twelve},
			{ExternalID: "C101", Title: "Reviewed Contrast", MediaType: "TV", Status: "UNKNOWN", EpisodeCount: &twelve},
			{ExternalID: "C103", Title: "Reviewed Unusable", MediaType: "TV", Status: "UNKNOWN", EpisodeCount: &thirteen},
		},
	}
	report, err := auditEpisodeTotals(bytes.NewReader(data), int64(len(data)), pin, reference, at, at)
	if err != nil || report.Compared != 3 || report.Match != 0 || report.Mismatch != 1 || report.Missing != 1 || report.Invalid != 1 {
		t.Fatalf("audit: %+v %v", report, err)
	}
	for i, expected := range []string{"missing", "mismatch", "invalid"} {
		row := report.Entries[i]
		if row.CollectionID != reference.Titles[i].ExternalID || row.Outcome != expected {
			t.Fatalf("unexpected audit outcome: %+v", row)
		}
		if expected == "mismatch" {
			if row.ArchiveReported == nil || *row.ArchiveReported != 13 || row.ReviewedRegular != 12 {
				t.Fatalf("reconciled conflicting facts instead of reporting them: %+v", row)
			}
		} else if row.ArchiveReported != nil {
			t.Fatalf("derived an unsupported total: %+v", row)
		}
	}
	body, err := json.Marshal(report)
	if err != nil || bytes.Contains(body, []byte("omit this")) || bytes.Contains(body, []byte("24:00")) {
		t.Fatalf("unsafe audit payload: %v %s", err, body)
	}
	if _, err := feed.Decode(bytes.NewReader(body), at); err == nil {
		t.Fatal("audit report was accepted as an importable feed")
	}
	candidate, err := convertArchive(bytes.NewReader(data), int64(len(data)), pin, []string{"C101"}, at, at)
	if err != nil || len(candidate.Titles) != 1 || candidate.Titles[0].EpisodeCount != nil {
		t.Fatalf("normal conversion leaked reported totals: %+v %v", candidate, err)
	}
	if out, err := AuditEpisodeTotals(bytes.NewReader(data), int64(len(data)), reference, at, at); !errors.Is(err, ErrArchive) || len(out.Entries) != 0 {
		t.Fatalf("production mode did not enforce pinned archive: %+v %v", out, err)
	}
	reference.Titles[1].EpisodeCount = &thirteen
	matched, err := auditEpisodeTotals(bytes.NewReader(data), int64(len(data)), pin, reference, at, at)
	if err != nil || matched.Match != 1 || matched.Mismatch != 0 {
		t.Fatalf("exact declared count not matched: %+v %v", matched, err)
	}
	for _, fake := range []func(*feed.Title){
		func(x *feed.Title) { x.ExternalID = "C999" },
		func(x *feed.Title) { x.ExternalID = "M101" },
		func(x *feed.Title) { x.EpisodeCount = nil },
		func(x *feed.Title) { x.MediaType = "SPECIAL" },
	} {
		src := reference
		src.Titles = append([]feed.Title{}, src.Titles...)
		fake(&src.Titles[1])
		if out, err := auditEpisodeTotals(bytes.NewReader(data), int64(len(data)), pin, src, at, at); !errors.Is(err, ErrScope) || len(out.Entries) != 0 {
			t.Fatalf("unresolved or unreviewed total accepted: %+v %v", out, err)
		}
	}
}

func TestDeclaredEpisodeTotalsDoNotInferValues(t *testing.T) {
	for _, raw := range []string{`"0"`, `" 12"`, `"012"`, `"-1"`, `"1e2"`, `12`, `""`, `"100001"`, `[]`} {
		if n, state := declaredEpisodeTotal(json.RawMessage(raw)); n != 0 || state != "invalid" {
			t.Fatalf("%s produced %d, %s", raw, n, state)
		}
	}
}
