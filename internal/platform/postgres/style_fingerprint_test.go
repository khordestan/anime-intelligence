package postgres_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogidentity"
)

func TestStyleHistoryFingerprint(t *testing.T) {
	_, owner, _, _ := testDB(t)
	ctx := context.Background()
	var source, target pgtype.UUID
	if source.Scan("30000000-0000-4000-8000-000000000611") != nil || target.Scan("30000000-0000-4000-8000-000000000612") != nil {
		t.Fatal("invalid fixture IDs")
	}
	queueExec(t, owner, `INSERT INTO anime(id,canonical_title) VALUES($1,'Synthetic exact title'),($2,'Synthetic exact title')`, source, target)
	valid := regexp.MustCompile("^style-history-v1:[0-9a-f]{64}$")
	read := func(a, b pgtype.UUID) string {
		t.Helper()
		impact, err := catalogidentity.InspectMergeImpact(ctx, owner, a, b)
		if err != nil || !valid.MatchString(impact.StyleHistoryFingerprint) {
			t.Fatalf("fingerprint: %v %s", err, impact.StyleHistoryFingerprint)
		}
		return impact.StyleHistoryFingerprint
	}
	previous := read(source, target)
	if read(target, source) == previous {
		t.Fatal("pair direction lost")
	}
	changed := func(label string) {
		t.Helper()
		next := read(source, target)
		if next == previous {
			t.Fatalf("unchanged after %s", label)
		}
		previous = next
	}
	queueExec(t, owner, `INSERT INTO anime_external_ids(anime_id,provider,external_id) VALUES($1,'synthetic-style','season')`, source)
	changed("mapped identity")
	queueExec(t, owner, `UPDATE anime_external_ids SET anime_id=$1 WHERE provider='synthetic-style'`, target)
	changed("mapping move")
	queueExec(t, owner, `UPDATE anime SET canonical_title='Synthetic revised' WHERE id=$1`, target)
	changed("target title")
	const insert = `INSERT INTO anime_feature_observations(anime_id,feature_id,value,confidence,source_kind,evidence,observed_at)
 SELECT $1,id,$2,1,'CURATED','{"reference":"https://example.test/review"}',$3 FROM anime_features WHERE feature_key='power.progression'`
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	queueExec(t, owner, insert, source, 1, at)
	changed("positive source observation")
	queueExec(t, owner, insert, source, 0, at.Add(time.Minute))
	changed("later zero")
	queueExec(t, owner, insert, target, 1, at)
	changed("competing survivor evidence")
	queueExec(t, owner, `UPDATE anime_feature_observations SET evidence='{"reference":"https://example.test/revised"}' WHERE anime_id=$1`, target)
	changed("citation-only correction")
	queueExec(t, owner, `UPDATE anime_feature_observations SET observed_at=$2 WHERE anime_id=$1 AND value=0`, source, at.Add(-time.Minute))
	changed("observation ordering")
	queueExec(t, owner, `UPDATE anime_feature_observations SET observed_at=$2 WHERE anime_id=$1 AND value=0`, source, at)
	changed("tied observation timestamps")
	queueExec(t, owner, `UPDATE anime_feature_observations SET id=gen_random_uuid() WHERE anime_id=$1 AND value=0`, source)
	changed("UUID tie-break key")
	queueExec(t, owner, `UPDATE anime_feature_observations SET source_kind='MODEL',model_version='synthetic-v1' WHERE anime_id=$1`, target)
	changed("ineligible survivor row")
	queueExec(t, owner, `UPDATE anime_feature_observations SET model_version='synthetic-v2' WHERE anime_id=$1`, target)
	changed("revision of excluded history")
	queueExec(t, owner, `UPDATE anime_feature_observations SET evidence=evidence WHERE anime_id=$1`, source)
	if read(source, target) != previous {
		t.Fatal("physical row rewrite changed fingerprint")
	}
	queueExec(t, owner, `UPDATE anime_features SET spoiler_sensitive=true WHERE feature_key='power.progression'`)
	changed("spoiler eligibility")
	queueExec(t, owner, `UPDATE anime_features SET active=false WHERE feature_key='power.progression'`)
	changed("inactive taxonomy even while spoiler-sensitive")
	queueExec(t, owner, `UPDATE anime_features SET active=true,spoiler_sensitive=false WHERE feature_key='power.progression'`)
	changed("restored taxonomy")
	queueExec(t, owner, "SET TIME ZONE 'Asia/Tokyo'")
	if read(source, target) != previous {
		t.Fatal("session time zone changed fingerprint")
	}
	queueExec(t, owner, insert, target, 0, time.Now().UTC().Add(3*time.Second))
	changed("future observation")
	if read(source, target) != previous {
		t.Fatal("unstable before effectiveness boundary")
	}
	deadline := time.Now().Add(10 * time.Second)
	for read(source, target) == previous {
		if time.Now().After(deadline) {
			t.Fatal("crossing observed_at did not invalidate fingerprint")
		}
		time.Sleep(100 * time.Millisecond)
	}
	stable := read(source, target)
	if read(source, target) != stable {
		t.Fatal("unstable after effectiveness boundary")
	}
}
