package madb

import (
	"encoding/json"
	"io"
	"strconv"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

type EpisodeTotalAuditEntry struct {
	CollectionID    string `json:"collectionId"`
	ArchiveReported *int   `json:"archiveReported,omitempty"`
	ReviewedRegular int    `json:"reviewedRegular"`
	Outcome         string `json:"outcome"`
}

type EpisodeTotalAudit struct {
	Version             int                      `json:"version"`
	ArchiveRelease      string                   `json:"archiveRelease"`
	AuditedAt           time.Time                `json:"auditedAt"`
	ReferenceObservedAt time.Time                `json:"referenceObservedAt"`
	Compared            int                      `json:"compared"`
	Match               int                      `json:"match"`
	Mismatch            int                      `json:"mismatch"`
	Missing             int                      `json:"missing"`
	Invalid             int                      `json:"invalid"`
	Entries             []EpisodeTotalAuditEntry `json:"entries"`
}

// AuditEpisodeTotals compares only explicit archive declarations against an
// independently reviewed same-edition crosswalk supplied by the caller. The
// result is an audit report, not a catalog snapshot and never an input to import.
func AuditEpisodeTotals(src io.ReaderAt, size int64, reference feed.Snapshot, auditedAt, now time.Time) (EpisodeTotalAudit, error) {
	return auditEpisodeTotals(src, size, archiveDigest, reference, auditedAt, now)
}

func auditEpisodeTotals(src io.ReaderAt, size int64, pin string, reference feed.Snapshot, auditedAt, now time.Time) (EpisodeTotalAudit, error) {
	if len(reference.Titles) == 0 || len(reference.Titles) > MaxTitles || reference.Validate(now) != nil ||
		reference.ObservedAt.After(auditedAt) {
		return EpisodeTotalAudit{}, ErrScope
	}
	ids := make([]string, len(reference.Titles))
	for i, title := range reference.Titles {
		if title.MediaType != "TV" || title.EpisodeCount == nil || *title.EpisodeCount <= 0 ||
			len(title.Episodes) > 0 || len(title.ConfirmedEpisodeDates) > 0 {
			return EpisodeTotalAudit{}, ErrScope
		}
		ids[i] = title.ExternalID
	}
	report := EpisodeTotalAudit{
		Version: 1, ArchiveRelease: "1.2.22", AuditedAt: auditedAt.UTC(),
		ReferenceObservedAt: reference.ObservedAt.UTC(), Compared: len(ids),
		Entries: make([]EpisodeTotalAuditEntry, 0, len(ids)),
	}
	raw := make(map[string]json.RawMessage, len(ids))
	_, err := projectArchive(src, size, pin, ids, auditedAt, now, func(id string, row collectionRow) {
		raw[id] = row.EpisodeTotal
	})
	if err != nil {
		return EpisodeTotalAudit{}, err
	}
	for i, id := range ids {
		expected := *reference.Titles[i].EpisodeCount
		record := EpisodeTotalAuditEntry{CollectionID: id, ReviewedRegular: expected}
		value, state := declaredEpisodeTotal(raw[id])
		switch {
		case state == "missing":
			record.Outcome = state
			report.Missing++
		case state == "invalid":
			record.Outcome = state
			report.Invalid++
		case value == expected:
			record.Outcome = "match"
			record.ArchiveReported = &value
			report.Match++
		default:
			record.Outcome = "mismatch"
			record.ArchiveReported = &value
			report.Mismatch++
		}
		report.Entries = append(report.Entries, record)
	}
	return report, nil
}

// The pinned archive declares this value as a decimal string. Never derive a
// TV total from a list of programs, program IDs, episode ranges, or dates.
func declaredEpisodeTotal(raw json.RawMessage) (int, string) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, "missing"
	}
	var text string
	if json.Unmarshal(raw, &text) != nil || len(text) == 0 || len(text) > 6 || text[0] == '0' {
		return 0, "invalid"
	}
	for _, c := range text {
		if c < '0' || c > '9' {
			return 0, "invalid"
		}
	}
	total, err := strconv.Atoi(text)
	if err != nil || total > 100000 {
		return 0, "invalid"
	}
	return total, "declared"
}
