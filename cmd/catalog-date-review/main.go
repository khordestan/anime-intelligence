// catalog-date-review compares an offline citation or manages an explicit single-date decision.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

func run() error {
	input := flag.String("input", "", "Reviewed neutral snapshot containing one installment")
	id := flag.String("anime-id", "", "Expected canonical installment UUID")
	ref := flag.String("reference", "", "Independently reviewed HTTPS citation for all proposed episode dates")
	prepare := flag.Bool("prepare", false, "Prepare one missing episode date and print its review receipt")
	accept := flag.String("accept", "", "Accept a prepared receipt after checking its preview")
	withdraw := flag.String("withdraw", "", "Withdraw a receipt")
	flag.Parse()
	decision := *accept != "" || *withdraw != ""
	if flag.NArg() != 0 || (*accept != "" && *withdraw != "") || (decision && (*prepare || *input != "" || *id != "" || *ref != "")) || (!decision && (*input == "" || *id == "" || *ref == "")) {
		return feed.ErrInvalid
	}
	now := time.Now().UTC()
	var s feed.Snapshot
	if !decision {
		f, err := os.Open(*input)
		if err != nil {
			return err
		}
		defer f.Close()
		s, err = feed.Decode(f, now)
		if err != nil {
			return err
		}
	}
	dsn := os.Getenv("CATALOG_DATABASE_URL")
	if dsn == "" {
		return catalogsync.ErrImport
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return catalogsync.ErrImport
	}
	cfg.ConnectTimeout = 5 * time.Second
	cfg.RuntimeParams["search_path"] = "pg_catalog,public"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return catalogsync.ErrImport
	}
	defer conn.Close(ctx)
	if *prepare || decision {
		if err := catalogsync.CheckDateReviewer(ctx, conn); err != nil {
			return err
		}
		var result catalogsync.DateDecision
		switch {
		case *prepare:
			result, err = catalogsync.PrepareSecondaryDate(ctx, conn, s, now, *id, *ref)
		case *accept != "":
			result, err = catalogsync.DecideSecondaryDate(ctx, conn, *accept, false)
		default:
			result, err = catalogsync.DecideSecondaryDate(ctx, conn, *withdraw, true)
		}
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	if err := catalogsync.CheckWriter(ctx, conn); err != nil {
		return err
	}
	result, err := catalogsync.ReviewSecondaryDates(ctx, conn, s, now, *id, *ref)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
func main() {
	if run() != nil {
		fmt.Fprintln(os.Stderr, "secondary date review failed")
		os.Exit(1)
	}
}
