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
)

func TestTheatricalAuditRequiresReviewedPairAndAgreedDays(t *testing.T) {
	const crosswalk = `{"titles":[
		{"key":"historical","nativeTitle":"映画","producerDay":"2001-07-20","reference":"https://example.test/one","collection":"C11","item":"M33"},
		{"key":"unresolved","nativeTitle":"映画","producerDay":"2001-07-20","reference":"https://example.test/two"}
	]}`
	c, err := readTheatricalReference(strings.NewReader(crosswalk))
	if err != nil {
		t.Fatal(err)
	}
	var collections, items []theatricalRow
	if err := json.Unmarshal([]byte(`[{"@id":"https://mediaarts-db.artmuseums.go.jp/id/C11","@type":"class:AnimationMovieSeries","rdfs:label":"映画","schema:startDate":"2001-07-20","schema:datePublished":"2001-07-20"}]`), &collections); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`[{"@id":"https://mediaarts-db.artmuseums.go.jp/id/M33","@type":"class:AnimationMovie","rdfs:label":"映画","schema:isPartOf":{"@id":"https://mediaarts-db.artmuseums.go.jp/id/C11"}}]`), &items); err != nil {
		t.Fatal(err)
	}
	result, err := compareTheatrical(collections, items, c)
	if err != nil || result.ExactDays != 1 || result.ReviewedPairs != 1 || result.NoReviewedIDPair != 1 ||
		len(result.Rows) != 2 || result.Rows[1].ExactLabelItems != 1 || result.Rows[1].Item != "" ||
		result.Rows[1].Outcome != "no_reviewed_id_pair" {
		t.Fatalf("unexpected result %+v %v", result, err)
	}
	for _, day := range []json.RawMessage{nil, json.RawMessage(`"2001-07-21"`), json.RawMessage(`"2001"`)} {
		collections[0].Published = day
		result, err = compareTheatrical(collections, items, c)
		if err != nil || result.ExactDays != 0 || result.DateDiscrepancy != 1 {
			t.Fatalf("missing or differing day was treated as confirmed: %+v %v", result, err)
		}
	}
	items[0].Parent.URI = resourceURL + "C99"
	if _, err := compareTheatrical(collections, items, c); !errors.Is(err, ErrScope) {
		t.Fatal("wrong collection accepted")
	}
}

func TestTheatricalArchiveRequiresExactPinAndSingleMember(t *testing.T) {
	pin := func(body []byte) string {
		h := sha256.Sum256(body)
		return hex.EncodeToString(h[:])
	}
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	w, err := z.Create("metadata210.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(`{"@graph":[{"@id":"https://mediaarts-db.artmuseums.go.jp/id/C11"}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	digest := pin(data.Bytes())
	if got, err := readTheatricalArchive(bytes.NewReader(data.Bytes()), "metadata210.json", digest); err != nil || len(got) != 1 {
		t.Fatalf("valid exact pin not readable: %v", err)
	}
	for _, params := range [][2]string{{"metadata210.json", strings.Repeat("0", 64)}, {"metadata205.json", digest}} {
		if _, err := readTheatricalArchive(bytes.NewReader(data.Bytes()), params[0], params[1]); !errors.Is(err, ErrArchive) {
			t.Fatal("wrong archive pin or member accepted")
		}
	}
	for _, input := range []string{
		`{"titles":[{"key":"one","nativeTitle":"映画","producerDay":"2001-07-20","reference":"https://example.test/one","collection":"C11"}]}`,
		`{"titles":[{"key":"one","nativeTitle":"映画","producerDay":"2001-07-20","reference":"https://example.test/one"}]}{}`,
	} {
		if _, err := readTheatricalReference(strings.NewReader(input)); !errors.Is(err, ErrScope) {
			t.Fatal("partial pair or trailing input was accepted")
		}
	}
}
