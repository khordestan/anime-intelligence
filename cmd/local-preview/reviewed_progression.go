package main

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

const progressionFixture = "docs/evidence/progression/"
const progressionProvider = "editorial-progression-sample"
const progressionReview = "https://github.com/khordestan/anime-intelligence/blob/main/docs/evidence/progression/PREVIEW.md"

// The fixture's original One-Punch Man ID is an acceptance-only identity;
// the preview keeps both viewer-facing starter IDs.
type progressionEdition struct {
	key, id, fixtureID, name, native, starterStatus string
	year, total                                     int
	styles                                          []string
	reference                                       string
}

const generalLeveling = "power.leveling_system"
const insideLeveling = "power.leveling_in_game"
const outsideLeveling = "power.leveling_outside_game"

var previewProgression = []progressionEdition{
	{"solo-leveling-s1", "10000000-0000-4000-8000-000000000001", "10000000-0000-4000-8000-000000000001", "Solo Leveling", "나 혼자만 레벨업", "FINISHED", 2024, 12, []string{generalLeveling, outsideLeveling}, "https://sololeveling-anime.net/1st/character/"},
	{"shangri-la-frontier-s1", "47a42743-31f7-461d-bcc5-9b0af6cc8d56", "47a42743-31f7-461d-bcc5-9b0af6cc8d56", "Shangri-La Frontier", "シャングリラ・フロンティア", "", 2023, 25, []string{generalLeveling, insideLeveling}, "https://anime.shangrilafrontier.com/1st2nd/en/"},
	{"bofuri-s1", "66ac28af-3b0c-46c6-8193-cd21a24bcbd5", "66ac28af-3b0c-46c6-8193-cd21a24bcbd5", "BOFURI: I Don't Want to Get Hurt, so I'll Max Out My Defense.", "痛いのは嫌なので防御力に極振りしたいと思います。", "", 2020, 12, []string{generalLeveling, insideLeveling}, "https://bofuri.jp/season1/story/episode.html"},
	{"shield-hero-s1", "7a99a543-b460-4fd0-abb6-763df31e76a9", "7a99a543-b460-4fd0-abb6-763df31e76a9", "The Rising of the Shield Hero", "盾の勇者の成り上がり", "", 2019, 25, []string{generalLeveling, outsideLeveling}, "https://shieldhero-anime.jp/en/1st/"},
	{"one-punch-man-s1", "10000000-0000-4000-8000-000000000006", "8baa0c8b-03b3-4f96-82d4-c08ed0259845", "One-Punch Man", "ワンパンマン", "RELEASING", 2015, 12, []string{"protagonist.overpowered"}, "https://www.viz.com/anime/tv-show/one-punch-man-video/video-unit/43"},
}

var errPreviewProgression = errors.New("could not load exact reviewed progression into the fresh preview")

func reviewedProgression(catalog, observations io.Reader, now time.Time) (feed.Snapshot, curation.Snapshot, error) {
	s, err := feed.Decode(catalog, now)
	if err != nil || s.Provider != progressionProvider || len(s.Titles) != len(previewProgression) {
		return feed.Snapshot{}, curation.Snapshot{}, errPreviewProgression
	}
	styles, err := curation.Decode(observations, now)
	if err != nil {
		return feed.Snapshot{}, curation.Snapshot{}, errPreviewProgression
	}
	type evidenceKey struct{ id, key string }
	type evidenceBinding struct{ id, ref string }
	approved := make(map[evidenceKey]evidenceBinding)
	for _, edition := range previewProgression {
		for _, key := range edition.styles {
			approved[evidenceKey{edition.fixtureID, key}] = evidenceBinding{edition.id, edition.reference}
		}
		found := false
		for i, item := range s.Titles {
			if item.ExternalID != edition.key {
				continue
			}
			// Only the documented base premise is reused. Do not silently
			// accept a fixture's schedules, relations or additional metadata.
			expected := feed.Title{ExternalID: edition.key, Title: edition.name, MediaType: "TV", Status: "UNKNOWN", SeasonNumber: 1, Synopsis: item.Synopsis}
			if !reflect.DeepEqual(item, expected) || item.Synopsis == "" {
				return feed.Snapshot{}, curation.Snapshot{}, errPreviewProgression
			}
			total := edition.total
			item.Status, item.NativeTitle, item.ReleaseYear, item.EpisodeCount = "FINISHED", edition.native, edition.year, &total
			if edition.key == "one-punch-man-s1" {
				item.Synonyms = []string{"One Punch Man"}
			}
			s.Titles[i], found = item, true
		}
		if !found {
			return feed.Snapshot{}, curation.Snapshot{}, errPreviewProgression
		}
	}
	if len(styles.Records) != len(approved) {
		return feed.Snapshot{}, curation.Snapshot{}, errPreviewProgression
	}
	for i, record := range styles.Records {
		binding, ok := approved[evidenceKey{record.AnimeID, record.FeatureKey}]
		if !ok || record.Reference != binding.ref || *record.Value != 1 || *record.Confidence != 1 {
			return feed.Snapshot{}, curation.Snapshot{}, errPreviewProgression
		}
		record.AnimeID = binding.id
		record.PublishReference = true // The exact publisher URL matched the reviewed edition and feature above.
		styles.Records[i] = record
	}
	return s, styles, nil
}

func seedPreviewProgression(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	catalog, err := os.Open(progressionFixture + "catalog.json")
	if err != nil {
		return errPreviewProgression
	}
	defer catalog.Close()
	observations, err := os.Open(progressionFixture + "features.json")
	if err != nil {
		return errPreviewProgression
	}
	defer observations.Close()
	s, styles, err := reviewedProgression(catalog, observations, now)
	if err != nil {
		return err
	}
	s, err = withPreviewGenres(s)
	if err != nil {
		return err
	}
	if err := installProgressionCatalog(ctx, admin, s, now); err != nil {
		return err
	}
	// The catalog has committed for the separate restricted curator role.
	// Only a fresh preview calls this, and it never exposes an account or
	// marks a rehearsal usable if either stage fails.
	if err := catalogsync.CheckWriter(ctx, curator); err != nil {
		return errPreviewProgression
	}
	result, err := curation.Apply(ctx, curator, styles, now)
	if err != nil || result.Inserted != len(styles.Records) {
		return errPreviewProgression
	}
	return nil
}

func installProgressionCatalog(ctx context.Context, admin *pgx.Conn, s feed.Snapshot, now time.Time) error {
	tx, err := admin.Begin(ctx)
	if err != nil {
		return errPreviewProgression
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(742019684)"); err != nil {
		return errPreviewProgression
	}
	if _, err := tx.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Offline reviewed season-one progression',true,$2)`, progressionProvider, progressionReview); err != nil {
		return errPreviewProgression
	}
	for _, e := range previewProgression {
		var conflict bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime WHERE id<>$1 AND
			(lower(regexp_replace(canonical_title,'[^[:alnum:]]','','g'))=lower(regexp_replace($2,'[^[:alnum:]]','','g'))
			OR lower(btrim(native_title))=lower($3)))
			OR EXISTS(SELECT 1 FROM catalog_metadata WHERE anime_id=$1)
			OR EXISTS(SELECT 1 FROM catalog_base_metadata WHERE anime_id=$1)`, e.id, e.name, e.native).Scan(&conflict)
		if err != nil || conflict {
			return errPreviewProgression
		}
		if e.starterStatus != "" {
			var exact bool
			starterName := e.name
			if e.key == "one-punch-man-s1" {
				starterName = "One Punch Man"
			}
			err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM anime WHERE id=$1 AND canonical_title=$2
				AND native_title=$3 AND media_type='TV' AND release_year=$4 AND episode_count=$5 AND status=$6 AND synopsis IS NULL)`,
				e.id, starterName, e.native, e.year, e.total, e.starterStatus).Scan(&exact)
			if err != nil || !exact {
				return errPreviewProgression
			}
		} else if _, err := tx.Exec(ctx, "INSERT INTO anime(id,canonical_title) VALUES($1,$2)", e.id, e.name); err != nil {
			return errPreviewProgression
		}
		if _, err := tx.Exec(ctx, "INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)", e.id, progressionProvider, e.key); err != nil {
			return errPreviewProgression
		}
	}
	result, err := catalogsync.ImportInTransaction(ctx, tx, s, now)
	if err != nil || result.Titles != len(previewProgression) || result.ScheduleRevisions != 0 || result.ConfirmedEpisodeDateRows != 0 || result.ReleaseEvents != 0 || result.SeasonAnnouncements != 0 {
		return errPreviewProgression
	}
	if err := tx.Commit(ctx); err != nil {
		return errPreviewProgression
	}
	return nil
}
