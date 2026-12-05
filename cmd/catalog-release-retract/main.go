// catalog-release-retract records reviewed retractions of stale episode notices.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func run() error {
	listTitle := flag.String("list-title", "", "list retraction candidates for this active canonical title UUID")
	afterEvent := flag.String("after-event", "", "nextCursor from a candidate result")
	event := flag.String("event", "", "published episode event UUID")
	revision := flag.String("revision", "", "reviewed latest schedule revision UUID")
	reference := flag.String("reference", "", "public HTTPS review reference")
	digest := flag.String("expected-digest", "", "digest returned by preview")
	apply := flag.Bool("apply", false, "record the reviewed retraction")
	flag.Parse()

	dsn := os.Getenv("CATALOG_PLACEHOLDER_MERGE_DATABASE_URL")
	var eventID, revisionID, titleID, cursor pgtype.UUID
	if flag.NArg() != 0 || dsn == "" {
		return errors.New("invalid retraction review inputs")
	}
	if *listTitle != "" {
		if titleID.Scan(*listTitle) != nil || (*afterEvent != "" && cursor.Scan(*afterEvent) != nil) ||
			*event != "" || *revision != "" || *reference != "" || *digest != "" || *apply {
			return errors.New("invalid candidate listing inputs")
		}
	} else if *reference == "" || (*apply && *digest == "") || *afterEvent != "" ||
		eventID.Scan(*event) != nil || revisionID.Scan(*revision) != nil {
		return errors.New("invalid retraction review inputs")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if titleID.Valid {
		return listCandidates(ctx, conn, titleID, cursor)
	}
	result := struct {
		ReviewDigest string  `json:"reviewDigest"`
		RetractionID *string `json:"retractionId,omitempty"`
	}{}
	if err := conn.QueryRow(ctx, `SELECT review_digest,retraction_id::text
		FROM public.review_episode_release_retraction($1,$2,$3,$4,$5)`,
		eventID, revisionID, *reference, *digest, *apply).Scan(&result.ReviewDigest, &result.RetractionID); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

type retractionCandidate struct {
	EventID          string     `json:"eventId"`
	RevisionID       string     `json:"revisionId"`
	EpisodeNumber    int        `json:"episodeNumber"`
	ReleaseTrack     string     `json:"releaseTrack"`
	PublishedAt      time.Time  `json:"publishedAt"`
	RevisedReleaseAt *time.Time `json:"revisedReleaseAt"`
	Provider         string     `json:"provider"`
	PendingDelivery  bool       `json:"pendingDelivery"`
}

func listCandidates(ctx context.Context, conn *pgx.Conn, title, cursor pgtype.UUID) error {
	rows, err := conn.Query(ctx, `SELECT event_id::text,revision_id::text,episode_number,release_track,
		published_at,revised_release_at,provider,pending_delivery
		FROM public.list_episode_release_retraction_candidates($1,$2)`, title, cursor)
	if err != nil {
		return err
	}
	defer rows.Close()
	result := struct {
		Items      []retractionCandidate `json:"items"`
		NextCursor string                `json:"nextCursor,omitempty"`
	}{Items: []retractionCandidate{}}
	for rows.Next() {
		var item retractionCandidate
		if err := rows.Scan(&item.EventID, &item.RevisionID, &item.EpisodeNumber, &item.ReleaseTrack, &item.PublishedAt,
			&item.RevisedReleaseAt, &item.Provider, &item.PendingDelivery); err != nil {
			return err
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	const pageSize = 100
	if len(result.Items) > pageSize {
		result.Items = result.Items[:pageSize]
		result.NextCursor = result.Items[pageSize-1].EventID
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

func main() {
	if run() != nil {
		fmt.Fprintln(os.Stderr, "Episode release retraction review failed.")
		os.Exit(1)
	}
}
