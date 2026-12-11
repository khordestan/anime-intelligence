package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

const classicBatchProvider = "offline-preview-classic-batch"
const classicBatchPath = "docs/evidence/preview-classic-batch/catalog.json"
const classicBatchName = "Offline preview: reviewed classic TV batch"
const classicBatchReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/preview-classic-batch/README.md"

var errClassicBatch = errors.New("could not load the reviewed classic TV batch into the fresh preview")

// Anchor only to these already reviewed television identities. The same
// label on an unmapped title, a remake or a special is not authority.
type classicAnchor struct {
	title, native string
	year, total   int
}

var classicAnchors = map[string]classicAnchor{
	"C10296": {"Naruto", "NARUTO", 2002, 220},
	"C12499": {"Code Geass: Lelouch of the Rebellion", "コードギアス 反逆のルルーシュ", 2006, 25},
	"C15838": {"Mob Psycho 100", "モブサイコ100", 2016, 12},
	"C8806":  {"Sailor Moon", "美少女戦士セーラームーン", 1992, 46},
}

type classicInstallment struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Native string `json:"native"`
	Year   int    `json:"year"`
	Total  int    `json:"total"`
}

type classicBatch struct {
	Version  int `json:"version"`
	Families []struct {
		Anchor       string               `json:"anchor"`
		Continuation []classicInstallment `json:"continuation"`
	} `json:"families"`
	Standalone []classicInstallment `json:"standalone"`
}

func decodeClassicBatch(r io.Reader, now time.Time) (feed.Snapshot, []string, error) {
	out := feed.Snapshot{Version: 1, Provider: classicBatchProvider, ObservedAt: now}
	const limit = 16 << 10
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(raw) > limit {
		return feed.Snapshot{}, nil, errClassicBatch
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var input classicBatch
	var extra any
	if d.Decode(&input) != nil || d.Decode(&extra) != io.EOF || input.Version != 1 || len(input.Families) != len(classicAnchors) {
		return feed.Snapshot{}, nil, errClassicBatch
	}
	keys, labels, natives := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for key, label := range classicAnchors {
		keys[key], labels[classicKey(label.title)], natives[strings.ToLower(label.native)] = true, true, true
	}
	add := func(i classicInstallment, previous string, year int) bool {
		label := classicKey(i.Title)
		native := strings.ToLower(strings.TrimSpace(i.Native))
		if i.Key == "" || i.Key != strings.TrimSpace(i.Key) || label == "" || keys[i.Key] || labels[label] ||
			(native != "" && natives[native]) || i.Total < 1 || i.Year <= year {
			return false
		}
		keys[i.Key], labels[label], natives[native] = true, true, true
		title := feed.Title{ExternalID: i.Key, Title: i.Title, NativeTitle: i.Native, MediaType: "TV",
			Status: "UNKNOWN", ReleaseYear: i.Year, EpisodeCount: &i.Total}
		if previous != "" {
			title.Relations = []feed.Relation{{ExternalID: previous, Type: "PREQUEL"}}
		}
		out.Titles = append(out.Titles, title)
		return true
	}
	var anchors []string
	seen := map[string]bool{}
	for _, family := range input.Families {
		anchor, ok := classicAnchors[family.Anchor]
		if !ok || seen[family.Anchor] || len(family.Continuation) == 0 {
			return feed.Snapshot{}, nil, errClassicBatch
		}
		seen[family.Anchor] = true
		anchors = append(anchors, family.Anchor)
		previous, year := family.Anchor, anchor.year
		for _, i := range family.Continuation {
			if !add(i, previous, year) {
				return feed.Snapshot{}, nil, errClassicBatch
			}
			previous, year = i.Key, i.Year
		}
	}
	for _, i := range input.Standalone {
		if !add(i, "", 1900) {
			return feed.Snapshot{}, nil, errClassicBatch
		}
	}
	if err := out.Validate(now); err != nil {
		return feed.Snapshot{}, nil, errClassicBatch
	}
	return out, anchors, nil
}

func classicKey(title string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}

// Keep the pre-genre and current fixture variants identical except for
// the reviewed labels, so a retained rehearsal can recognize them exactly.
func loadClassicPreviewBatch(now time.Time, continuationGenres bool) (reviewedPreviewBatch, []string, error) {
	file, err := os.Open(classicBatchPath)
	if err != nil {
		return reviewedPreviewBatch{}, nil, errClassicBatch
	}
	defer file.Close()
	snapshot, anchors, err := decodeClassicBatch(file, now)
	if err != nil {
		return reviewedPreviewBatch{}, nil, err
	}
	snapshot, err = withPreviewGenres(snapshot)
	if err != nil {
		return reviewedPreviewBatch{}, nil, errClassicBatch
	}
	if continuationGenres {
		snapshot, err = withPreviewContinuationGenres(snapshot)
		if err != nil {
			return reviewedPreviewBatch{}, nil, errClassicBatch
		}
	}
	snapshot, dates, err := withReviewedFinaleDates(snapshot)
	if err != nil {
		return reviewedPreviewBatch{}, nil, errClassicBatch
	}
	return reviewedPreviewBatch{snapshot, classicBatchName, classicBatchReview, dates}, anchors, nil
}

func seedClassicBatch(ctx context.Context, admin *pgx.Conn, now time.Time) error {
	batch, anchors, err := loadClassicPreviewBatch(now, true)
	if err != nil {
		return err
	}
	snapshot := batch.snapshot
	tx, err := admin.Begin(ctx)
	if err != nil {
		return errClassicBatch
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	// Register only a local factual snapshot, never a network provider.
	if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,$2,true,$3)`, classicBatchProvider, batch.name, batch.review); err != nil {
		return errClassicBatch
	}
	for _, id := range anchors {
		a := classicAnchors[id]
		tag, err := tx.Exec(ctx, `INSERT INTO anime_external_ids(anime_id,provider,external_id)
			SELECT a.id,$1,$2 FROM anime a
			JOIN anime_external_ids i ON i.anime_id=a.id
			JOIN data_sources d ON d.provider_key=i.provider
			JOIN catalog_metadata m ON m.anime_id=a.id AND m.source_id=d.id
			WHERE i.provider=$3 AND i.external_id=$2 AND a.canonical_title=$4 AND a.native_title=$5
			AND a.media_type='TV' AND a.release_year=$6 AND a.episode_count=$7`,
			classicBatchProvider, id, reviewedTVProvider, a.title, a.native, a.year, a.total)
		if err != nil || tag.RowsAffected() != 1 {
			return errClassicBatch
		}
	}
	for _, title := range snapshot.Titles {
		var conflict bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime
			WHERE lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g'))=$1
			OR ($2<>'' AND lower(btrim(native_title))=lower($2)))`, classicKey(title.Title), title.NativeTitle).Scan(&conflict)
		if err != nil || conflict {
			return errClassicBatch
		}
	}
	if err := bindNewPreviewTitles(ctx, tx, classicBatchProvider, snapshot.Titles); err != nil {
		return errClassicBatch
	}
	result, err := catalogsync.ImportInTransaction(ctx, tx, snapshot, now)
	if err != nil || result.Titles != len(snapshot.Titles) || result.UnresolvedRelations != 0 ||
		result.ScheduleRevisions != 0 || result.ConfirmedEpisodeDateRows != batch.dates || result.SkippedConfirmedEpisodeDateRows != 0 || result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 {
		return errClassicBatch
	}
	if err := tx.Commit(ctx); err != nil {
		return errClassicBatch
	}
	return nil
}
