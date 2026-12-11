package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/curation"
)

const demoProvider = "offline-local-preview"

func seedPreviewCatalog(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	if err := seedAcademyPreview(ctx, admin, curator, now); err != nil {
		return err
	}

	if err := seedPreviewProgression(ctx, admin, curator, now); err != nil {
		return err
	}

	if err := seedLevelingCases(ctx, admin, curator, now); err != nil {
		return err
	}

	if err := seedPreviewDanmachi(ctx, admin, now); err != nil {
		return err
	}

	if err := seedNumberedSeasons(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedRecentFranchises(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedDandadan(ctx, admin, now); err != nil {
		return err
	}
	if err := seedReviewedJujutsuKaisen(ctx, admin, now); err != nil {
		return err
	}
	if err := seedReviewedAlternateAdaptations(ctx, admin, now); err != nil {
		return err
	}
	if err := seedReviewedEdgerunners(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedFantasy(ctx, admin, now); err != nil {
		return err
	}

	if err := seedMisfitTsukimichi(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedSwordArtOnline(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedOrdinalScaleStyle(ctx, admin, curator, now); err != nil {
		return err
	}

	if err := seedPreviewOvergeared(ctx, admin, curator, now); err != nil {
		return err
	}

	if err := seedProgressionContinuations(ctx, admin, now); err != nil {
		return err
	}
	if err := seedReturningIsekai(ctx, admin, now); err != nil {
		return err
	}
	if err := seedContinuationStyles(ctx, admin, curator, now); err != nil {
		return err
	}

	if err := seedReviewedTV(ctx, admin, now); err != nil {
		return err
	}

	if err := seedClassicBatch(ctx, admin, now); err != nil {
		return err
	}
	if err := seedReviewedCodeGeass(ctx, admin, now); err != nil {
		return err
	}

	if err := seedBleachContinuation(ctx, admin, now); err != nil {
		return err
	}

	if _, err := seedTitanSeasons(ctx, admin, now); err != nil {
		return err
	}

	if _, err := seedTitanFinalSeasons(ctx, admin, now); err != nil {
		return err
	}

	if err := seedDoroRehearsal(ctx, admin, now); err != nil {
		return err
	}

	if err := seedBlackClover(ctx, admin, now); err != nil {
		return err
	}

	if err := seedPreviewFrieren(ctx, admin, now); err != nil {
		return err
	}

	if err := seedPreviewDemonSlayer(ctx, admin, now); err != nil {
		return err
	}

	if err := seedPreviewFilms(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedBroadcaster(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedTVNumbering(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedTheatricalContinuations(ctx, admin, now); err != nil {
		return err
	}

	if err := seedReviewedDiscoveryStyles(ctx, admin, curator, now); err != nil {
		return err
	}

	if err := seedReviewedNarrativeStyles(ctx, admin, curator, now); err != nil {
		return err
	}

	return seedNewPreviewSnapshot(ctx, admin, previewRelease(now, false), now,
		"Offline synthetic local preview", "https://example.test/local-preview", 0)
}

func seedAcademyPreview(ctx context.Context, admin, curator *pgx.Conn, now time.Time) error {
	const fixture = "docs/evidence/academy-dungeon/"
	catalogFile, err := os.Open(fixture + "catalog.json")
	if err != nil {
		return errors.New("could not open the reviewed preview catalog")
	}
	defer catalogFile.Close()
	catalog, err := feed.Decode(catalogFile, now)
	if err != nil {
		return errors.New("could not decode the reviewed preview catalog")
	}
	catalog, err = withPreviewGenres(catalog)
	if err != nil {
		return err
	}
	catalog, err = withAcademyFirstSeasonTotals(catalog)
	if err != nil {
		return err
	}
	styleFile, err := os.Open(fixture + "features.json")
	if err != nil {
		return errors.New("could not open the reviewed preview styles")
	}
	defer styleFile.Close()
	styles, err := curation.Decode(styleFile, now)
	if err != nil {
		return errors.New("could not decode the reviewed preview styles")
	}
	return seedEvidence(ctx, admin, curator, catalog, styles, now)
}

func seedEvidence(ctx context.Context, admin, curator *pgx.Conn, catalog feed.Snapshot, styles curation.Snapshot, now time.Time) error {
	// These exact IDs are the reviewed offline fixture's canonical crosswalk.
	// Do not match by display title or infer seasons.
	exact := map[string]int{"wistoria-s1": 1, "mashle-s1": 2, "little-witch-tv": 3, "danmachi-s1": 4, "delicious-s1": 5}
	if catalog.Provider != "editorial-setting-s1" || len(catalog.Titles) != len(exact) {
		return errors.New("unexpected reviewed fixture identity")
	}
	if _, err := admin.Exec(ctx, `INSERT INTO data_sources(provider_key,display_name,enabled,policy_url)
		VALUES($1,'Offline editorial setting sample',true,'https://example.test/local-preview')`, catalog.Provider); err != nil {
		return errors.New("could not prepare the reviewed catalog fixture")
	}
	for _, title := range catalog.Titles {
		n := exact[title.ExternalID]
		if n == 0 || title.SeasonNumber != 1 {
			return errors.New("unexpected reviewed fixture title")
		}
		id := fmt.Sprintf("33100000-0000-4000-8000-%012d", n)
		if _, err := admin.Exec(ctx, "INSERT INTO anime(id,canonical_title) VALUES($1,$2)", id, title.Title); err != nil {
			return errors.New("could not seed exact reviewed catalog titles")
		}
		if _, err := admin.Exec(ctx, "INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,$2,$3)", id, catalog.Provider, title.ExternalID); err != nil {
			return errors.New("could not seed exact reviewed catalog mappings")
		}
	}
	if result, err := catalogsync.Import(ctx, admin, catalog, now); err != nil || result.ReleaseEvents != 0 || result.ScheduleRevisions != 0 {
		return errors.New("could not load the reviewed preview catalog")
	}
	if err := catalogsync.CheckWriter(ctx, curator); err != nil {
		return errors.New("local preview requires the restricted curator role")
	}
	if _, err := curation.Apply(ctx, curator, styles, now); err != nil {
		return errors.New("could not load the reviewed preview styles")
	}
	return nil
}

func previewRelease(at time.Time, confirmed bool) feed.Snapshot {
	total := 3
	one := feed.Title{ExternalID: "one", Title: "Local Preview: Sample Season 1", MediaType: "TV", Status: "FINISHED", SeasonNumber: 1, EpisodeCount: &total}
	two := feed.Title{ExternalID: "two", Title: "Local Preview: Sample Season 2", MediaType: "TV", Status: "RELEASING", SeasonNumber: 2, EpisodeCount: &total,
		Relations: []feed.Relation{{ExternalID: "one", Type: "PREQUEL"}}}
	titles := []feed.Title{one, two}
	if confirmed {
		two.Episodes = []feed.Episode{{Number: 1, Track: "SUB", ReleasedAt: &at}}
		titles = []feed.Title{two}
	}
	return feed.Snapshot{Version: 1, Provider: demoProvider, ObservedAt: at, Titles: titles}
}
