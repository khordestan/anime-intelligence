package madb

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const movieCollectionClass = "class:AnimationMovieSeries"
const movieItemClass = "class:AnimationMovie"

var movieItemID = regexp.MustCompile(`^M[1-9][0-9]{0,10}$`)

type theatricalReference struct {
	Titles []theatricalTitle `json:"titles"`
}

type theatricalTitle struct {
	Key         string `json:"key"`
	NativeTitle string `json:"nativeTitle"`
	ProducerDay string `json:"producerDay"`
	Reference   string `json:"reference"`
	Collection  string `json:"collection,omitempty"`
	Item        string `json:"item,omitempty"`
}

type theatricalRow struct {
	collectionRow
	Parent struct {
		URI string `json:"@id"`
	} `json:"schema:isPartOf"`
}

type TheatricalAudit struct {
	Dataset          string               `json:"dataset"`
	Titles           int                  `json:"titles"`
	ReviewedPairs    int                  `json:"reviewedPairs"`
	ExactDays        int                  `json:"exactDays"`
	DateDiscrepancy  int                  `json:"dateDiscrepancy"`
	NoReviewedIDPair int                  `json:"noReviewedIdPair"`
	Rows             []TheatricalAuditRow `json:"rows"`
}

type TheatricalAuditRow struct {
	Key                   string `json:"key"`
	Collection            string `json:"collection,omitempty"`
	Item                  string `json:"item,omitempty"`
	Outcome               string `json:"outcome"`
	ExactLabelCollections int    `json:"exactLabelCollections"`
	ExactLabelItems       int    `json:"exactLabelItems"`
}

// AuditTheatrical observes two pinned offline files. It does not import catalog
// rows, treat work or package dates as theatrical dates, or confirm availability.
func AuditTheatrical(collections, items, reference io.Reader) (TheatricalAudit, error) {
	c, err := readTheatricalArchive(collections, "metadata210.json", "7f02171ff504be469e88fd8ea88d4159db2a0ec3f2e8d057fde3bb7c653ee045")
	if err != nil {
		return TheatricalAudit{}, err
	}
	m, err := readTheatricalArchive(items, "metadata205.json", "529f8a0b033fa22aca4a08bbebcf1e8c732dfa86eb5f634fb58a23cdda9c4182")
	if err != nil {
		return TheatricalAudit{}, err
	}
	review, err := readTheatricalReference(reference)
	if err != nil {
		return TheatricalAudit{}, err
	}
	return compareTheatrical(c, m, review)
}

func readTheatricalArchive(src io.Reader, member, digest string) ([]theatricalRow, error) {
	if src == nil {
		return nil, ErrArchive
	}
	data, err := io.ReadAll(io.LimitReader(src, maxArchive+1))
	hash := sha256.Sum256(data)
	if err != nil || len(data) > maxArchive || hex.EncodeToString(hash[:]) != digest {
		return nil, ErrArchive
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 1 {
		return nil, ErrArchive
	}
	f := z.File[0]
	if f.Name != member || !f.Mode().IsRegular() || f.UncompressedSize64 > maxUnpacked {
		return nil, ErrArchive
	}
	r, err := f.Open()
	if err != nil {
		return nil, ErrArchive
	}
	defer r.Close()
	bounded := &io.LimitedReader{R: r, N: maxUnpacked + 1}
	dec := json.NewDecoder(bounded)
	var a struct {
		Rows []theatricalRow `json:"@graph"`
	}
	if dec.Decode(&a) != nil || len(a.Rows) == 0 || !eofJSON(dec) || bounded.N <= 0 {
		return nil, ErrArchive
	}
	return a.Rows, nil
}

func eofJSON(d *json.Decoder) bool {
	var extra json.RawMessage
	return d.Decode(&extra) == io.EOF
}

func readTheatricalReference(src io.Reader) (theatricalReference, error) {
	var r theatricalReference
	if src == nil {
		return r, ErrScope
	}
	limited := &io.LimitedReader{R: src, N: 32*1024 + 1}
	d := json.NewDecoder(limited)
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || len(r.Titles) == 0 || len(r.Titles) > MaxTitles || !eofJSON(d) || limited.N <= 0 {
		return theatricalReference{}, ErrScope
	}
	keys, collections, items := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, t := range r.Titles {
		ref, err := url.Parse(t.Reference)
		_, dateErr := time.Parse("2006-01-02", t.ProducerDay)
		if t.Key == "" || len(t.Key) > 100 || strings.TrimSpace(t.Key) != t.Key || keys[t.Key] ||
			t.NativeTitle == "" || strings.TrimSpace(t.NativeTitle) != t.NativeTitle || dateErr != nil ||
			err != nil || ref.Scheme != "https" || ref.Hostname() == "" || ref.User != nil ||
			(t.Collection == "") != (t.Item == "") {
			return theatricalReference{}, ErrScope
		}
		keys[t.Key] = true
		if t.Collection != "" {
			if !collection.MatchString(t.Collection) || !movieItemID.MatchString(t.Item) || collections[t.Collection] || items[t.Item] {
				return theatricalReference{}, ErrScope
			}
			collections[t.Collection], items[t.Item] = true, true
		}
	}
	return r, nil
}

func compareTheatrical(collections, items []theatricalRow, reference theatricalReference) (TheatricalAudit, error) {
	result := TheatricalAudit{Dataset: "MADB 1.2.22", Titles: len(reference.Titles)}
	for _, t := range reference.Titles {
		row := TheatricalAuditRow{Key: t.Key, Collection: t.Collection, Item: t.Item}
		var c, m theatricalRow
		var cs, ms int
		for _, record := range collections {
			if safeText(record.Label) == t.NativeTitle {
				row.ExactLabelCollections++
			}
			if record.URI == resourceURL+t.Collection {
				c, cs = record, cs+1
			}
		}
		for _, record := range items {
			if safeText(record.Label) == t.NativeTitle {
				row.ExactLabelItems++
			}
			if record.URI == resourceURL+t.Item {
				m, ms = record, ms+1
			}
		}
		if t.Collection == "" {
			// A title scan does not authorize an association, even if unique.
			row.Outcome = "no_reviewed_id_pair"
			result.NoReviewedIDPair++
		} else {
			if cs != 1 || ms != 1 || safeText(c.Class) != movieCollectionClass || safeText(m.Class) != movieItemClass ||
				m.Parent.URI != c.URI || safeText(c.Label) != t.NativeTitle || safeText(m.Label) != t.NativeTitle {
				return TheatricalAudit{}, ErrScope
			}
			result.ReviewedPairs++
			if safeText(c.Started) == t.ProducerDay && safeText(c.Published) == t.ProducerDay {
				row.Outcome = "exact_producer_day"
				result.ExactDays++
			} else {
				row.Outcome = "collection_date_discrepancy"
				result.DateDiscrepancy++
			}
		}
		result.Rows = append(result.Rows, row)
	}
	return result, nil
}
