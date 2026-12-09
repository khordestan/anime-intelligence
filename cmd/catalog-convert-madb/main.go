// catalog-convert-madb reads one pinned offline MADB archive and writes a
// minimal catalog-check candidate. It has no database or network connection.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/providers/madb"
)

func run(args []string, dst io.Writer, now time.Time) error {
	flags := flag.NewFlagSet("catalog-convert-madb", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	input := flags.String("input", "", "Local, unchanged MADB 1.2.22 metadata207_json.zip")
	ids := flags.String("ids", "", "Comma-separated reviewed regular-series collection IDs")
	audit := flags.String("audit-episode-totals", "", "independently reviewed TV crosswalk JSON (audit only, instead of -ids)")
	at := flags.String("observed-at", "", "Actual review observation time, RFC3339")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err := fmt.Fprintln(dst, "usage: catalog-convert-madb -input=metadata207_json.zip (-ids=C123,C456 | -audit-episode-totals=reviewed.json) -observed-at=<RFC3339>")
			return err
		}
		return madb.ErrScope
	}
	observed, err := time.Parse(time.RFC3339Nano, *at)
	if err != nil || flags.NArg() != 0 || *input == "" || (*ids == "") == (*audit == "") || strings.Count(*ids, ",") >= madb.MaxTitles {
		return madb.ErrScope
	}
	file, err := os.Open(*input)
	if err != nil {
		return madb.ErrArchive
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return madb.ErrArchive
	}
	if *audit != "" {
		review, err := os.Open(*audit)
		if err != nil {
			return madb.ErrScope
		}
		defer review.Close()
		reference, err := feed.Decode(review, now)
		if err != nil {
			return madb.ErrScope
		}
		report, err := madb.AuditEpisodeTotals(file, info.Size(), reference, observed, now)
		if err != nil {
			return err
		}
		return json.NewEncoder(dst).Encode(report)
	}
	out, err := madb.ConvertPinnedArchive(file, info.Size(), strings.Split(*ids, ","), observed, now)
	if err != nil {
		return err
	}
	return json.NewEncoder(dst).Encode(out)
}

func main() {
	if err := run(os.Args[1:], os.Stdout, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
