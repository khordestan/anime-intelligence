// catalog-fetch-shoboi makes one explicitly reviewed schedule lookup.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
	"github.com/khordestan/anime-intelligence/internal/providers/shoboi"
)

func run() error {
	reviewed := flag.Bool("reviewed", false, "Confirm explicit review of this title, channel, episode mapping, and permitted retrieval")
	tid := flag.Int("tid", 0, "Reviewed Shoboi title ID")
	channel := flag.Int("channel", 0, "Reviewed Japanese channel ID")
	title := flag.String("title", "", "Reviewed title label (not imported as metadata)")
	season := flag.Int("season", 0, "Canonical season number")
	part := flag.Int("part", 0, "Canonical part number")
	first := flag.Int("first", 0, "First source episode number of the installment")
	last := flag.Int("last", 0, "Last reviewed source episode number of the installment")
	from := flag.String("from", "", "Inclusive YYYY-MM-DD in Japan")
	until := flag.String("until", "", "Exclusive YYYY-MM-DD in Japan")
	flag.Parse()
	if !*reviewed || flag.NArg() != 0 || *season < 1 || *season > 2147483647 || *part < 0 || *part > 2147483647 {
		return feed.ErrInvalid
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return shoboi.ErrLookup
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := shoboi.FetchReview(ctx, filepath.Join(dir, "anime-intelligence", "shoboi"),
		shoboi.Review{TitleID: *tid, ChannelID: *channel, Title: *title, Season: int32(*season), Part: int32(*part), First: *first, Last: *last},
		shoboi.LookupWindow{From: *from, Until: *until})
	if err != nil {
		return err
	}
	if out.Cached {
		fmt.Fprintln(os.Stderr, "Using saved observation; observedAt was not refreshed")
	}
	return json.NewEncoder(os.Stdout).Encode(out.Snapshot)
}

func main() {
	if err := run(); err != nil {
		var pause *shoboi.CooldownError
		if errors.As(err, &pause) {
			fmt.Fprintln(os.Stderr, pause)
		} else {
			fmt.Fprintln(os.Stderr, "Shoboi schedule lookup failed; check the reviewed scope and saved state")
		}
		os.Exit(1)
	}
}
