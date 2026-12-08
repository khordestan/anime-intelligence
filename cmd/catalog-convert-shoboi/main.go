// catalog-convert-shoboi normalizes one reviewed offline ProgLookup document.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/providers/shoboi"
)

func run() error {
	input := flag.String("input", "", "Saved ProgLookup XML response")
	observed := flag.String("observed-at", "", "Actual retrieval timestamp in RFC3339")
	tid := flag.Int("tid", 0, "Reviewed Shoboi title ID")
	channel := flag.Int("channel", 0, "Reviewed Japanese channel ID")
	title := flag.String("title", "", "Reviewed title label (not imported as metadata)")
	season := flag.Int("season", 0, "Reviewed canonical season number")
	part := flag.Int("part", 0, "Reviewed canonical part number, if applicable")
	first := flag.Int("first", 0, "First source episode number in this installment (required even for 1)")
	last := flag.Int("last", 0, "Last source episode number reviewed for this installment")
	flag.Parse()
	observedAt, err := time.Parse(time.RFC3339Nano, *observed)
	if err != nil || flag.NArg() != 0 || *season < 1 || *season > 2147483647 || *part < 0 || *part > 2147483647 {
		return feed.ErrInvalid
	}
	f, err := os.Open(*input)
	if err != nil {
		return feed.ErrInvalid
	}
	defer f.Close()
	out, err := shoboi.Convert(f, shoboi.Review{
		TitleID: *tid, ChannelID: *channel, Title: *title, Season: int32(*season), Part: int32(*part), First: *first, Last: *last,
	}, observedAt, time.Now())
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func main() {
	if run() != nil {
		fmt.Fprintln(os.Stderr, "Shoboi schedule conversion failed")
		os.Exit(1)
	}
}
