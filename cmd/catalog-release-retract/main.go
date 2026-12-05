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
	event := flag.String("event", "", "published episode event UUID")
	revision := flag.String("revision", "", "reviewed latest schedule revision UUID")
	reference := flag.String("reference", "", "public HTTPS review reference")
	digest := flag.String("expected-digest", "", "digest returned by preview")
	apply := flag.Bool("apply", false, "record the reviewed retraction")
	flag.Parse()

	dsn := os.Getenv("CATALOG_PLACEHOLDER_MERGE_DATABASE_URL")
	var eventID, revisionID pgtype.UUID
	if flag.NArg() != 0 || dsn == "" || *reference == "" || (*apply && *digest == "") ||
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

func main() {
	if run() != nil {
		fmt.Fprintln(os.Stderr, "Episode release retraction review failed.")
		os.Exit(1)
	}
}
