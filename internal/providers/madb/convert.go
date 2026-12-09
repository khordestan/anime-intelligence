// Package madb projects a bounded selection from a pinned, offline Media Arts
// Database archive. It does not retrieve sources or assert availability.
package madb

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const (
	archiveDigest = "329af44cd6ae30650d5302a15a96cacc812ae55b3a3b63686066e37e054b8129"
	resourceURL   = "https://mediaarts-db.artmuseums.go.jp/id/"
	archiveName   = "metadata207.json"
	maxArchive    = 8 << 20
	maxUnpacked   = 16 << 20
	MaxTitles     = 20
)

var (
	ErrArchive = errors.New("invalid or unreviewed Media Arts Database archive")
	ErrScope   = errors.New("invalid or unresolved Media Arts Database collection selection")
	collection = regexp.MustCompile(`^C[1-9][0-9]{0,10}$`)
)

type collectionRow struct {
	URI          string          `json:"@id"`
	Class        json.RawMessage `json:"@type"`
	Label        json.RawMessage `json:"rdfs:label"`
	Started      json.RawMessage `json:"schema:startDate"`
	Published    json.RawMessage `json:"schema:datePublished"`
	EpisodeTotal json.RawMessage `json:"schema:numberOfEpisodes"`
}

// ConvertPinnedArchive accepts the published 1.2.22 regular-series JSON ZIP
// byte-for-byte, and only returns explicitly selected canonical source IDs.
func ConvertPinnedArchive(src io.ReaderAt, size int64, ids []string, observedAt, now time.Time) (feed.Snapshot, error) {
	return convertArchive(src, size, archiveDigest, ids, observedAt, now)
}

func convertArchive(src io.ReaderAt, size int64, expected string, ids []string, observedAt, now time.Time) (feed.Snapshot, error) {
	return projectArchive(src, size, expected, ids, observedAt, now, nil)
}

func projectArchive(src io.ReaderAt, size int64, expected string, ids []string, observedAt, now time.Time, inspect func(string, collectionRow)) (feed.Snapshot, error) {
	out := feed.Snapshot{Version: 1, Provider: "madb-offline-review", ObservedAt: observedAt.UTC()}
	if len(ids) == 0 || len(ids) > MaxTitles || observedAt.IsZero() || observedAt.After(now) {
		return feed.Snapshot{}, ErrScope
	}
	selected := make(map[string]int, len(ids))
	for i, id := range ids {
		if !collection.MatchString(id) {
			return feed.Snapshot{}, ErrScope
		}
		if _, exists := selected[resourceURL+id]; exists {
			return feed.Snapshot{}, ErrScope
		}
		selected[resourceURL+id] = i
	}

	if src == nil || size < 1 || size > maxArchive {
		return feed.Snapshot{}, ErrArchive
	}
	// Parse the exact bytes that passed the pin, even if the input file
	// can change on disk. Compressed and expanded sizes are both bounded.
	zipped, err := io.ReadAll(io.NewSectionReader(src, 0, size))
	digest := sha256.Sum256(zipped)
	if err != nil || int64(len(zipped)) != size || hex.EncodeToString(digest[:]) != expected {
		return feed.Snapshot{}, ErrArchive
	}
	archive, err := zip.NewReader(bytes.NewReader(zipped), size)
	if err != nil || len(archive.File) != 1 {
		return feed.Snapshot{}, ErrArchive
	}
	member := archive.File[0]
	if member.Name != archiveName || !member.Mode().IsRegular() || member.UncompressedSize64 == 0 || member.UncompressedSize64 > maxUnpacked {
		return feed.Snapshot{}, ErrArchive
	}
	file, err := member.Open()
	if err != nil {
		return feed.Snapshot{}, ErrArchive
	}
	defer file.Close()

	found := make(map[int]bool, len(ids))
	out.Titles = make([]feed.Title, len(ids))
	reader := &io.LimitedReader{R: file, N: maxUnpacked + 1}
	decoder := json.NewDecoder(reader)
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return feed.Snapshot{}, ErrArchive
	}
	seenGraph := false
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return feed.Snapshot{}, ErrArchive
		}
		if key != "@graph" {
			var ignored json.RawMessage
			if err := decoder.Decode(&ignored); err != nil {
				return feed.Snapshot{}, ErrArchive
			}
			continue
		}
		if token, err := decoder.Token(); seenGraph || err != nil || token != json.Delim('[') {
			return feed.Snapshot{}, ErrArchive
		}
		seenGraph = true
		for decoder.More() {
			var row collectionRow
			if err := decoder.Decode(&row); err != nil {
				return feed.Snapshot{}, ErrArchive
			}
			index, matched := selected[row.URI]
			if !matched {
				continue
			}
			if found[index] {
				return feed.Snapshot{}, ErrScope
			}
			class, label := safeText(row.Class), safeText(row.Label)
			if class != "class:AnimationTVRegularSeries" || label == "" {
				return feed.Snapshot{}, ErrScope
			}
			out.Titles[index] = feed.Title{
				ExternalID: ids[index], Title: label, MediaType: "UNKNOWN", Status: "UNKNOWN",
				ReleaseYear: agreedYear(row.Started, row.Published),
			}
			if inspect != nil {
				inspect(ids[index], row)
			}
			found[index] = true
		}
		if token, err := decoder.Token(); err != nil || token != json.Delim(']') {
			return feed.Snapshot{}, ErrArchive
		}
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') || !seenGraph {
		return feed.Snapshot{}, ErrArchive
	}
	if _, err := decoder.Token(); err != io.EOF || reader.N <= 0 {
		return feed.Snapshot{}, ErrArchive
	}
	if len(found) != len(ids) || out.Validate(now) != nil {
		return feed.Snapshot{}, ErrScope
	}
	return out, nil
}

func safeText(value json.RawMessage) string {
	var out string
	if json.Unmarshal(value, &out) != nil ||
		strings.IndexFunc(out, func(r rune) bool { return unicode.IsControl(r) || r == unicode.ReplacementChar }) >= 0 {
		return ""
	}
	return strings.TrimSpace(out)
}

// The two fields have different date meanings. A year is usable only when
// all present, parseable values agree. No timezone or day is inferred.
func agreedYear(values ...json.RawMessage) int {
	year := 0
	for _, value := range values {
		if len(value) == 0 || string(value) == "null" {
			continue
		}
		text := safeText(value)
		t, err := time.Parse("2006-01-02", text)
		if err != nil {
			return 0
		}
		if t.Year() < 1900 || (year != 0 && year != t.Year()) {
			return 0
		}
		year = t.Year()
	}
	return year
}
