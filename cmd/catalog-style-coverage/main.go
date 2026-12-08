package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
)

func run(args []string, dsn string, stdout io.Writer) error {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		_, err := fmt.Fprintln(stdout, "usage: CATALOG_DATABASE_URL=<diagnostics connection> catalog-style-coverage")
		return err
	}
	if len(args) != 0 || dsn == "" {
		return catalogsync.ErrStatus
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return catalogsync.ErrStatus
	}
	config.ConnectTimeout = 5 * time.Second
	config.RuntimeParams["search_path"] = "pg_catalog,public"
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return catalogsync.ErrStatus
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = conn.Close(cleanup)
	}()
	if err := catalogsync.CheckDiagnosticsReader(ctx, conn); err != nil {
		return catalogsync.ErrStatus
	}
	out, err := catalogsync.InspectReviewedStyleCoverage(ctx, conn)
	if err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(out)
}

func main() {
	if run(os.Args[1:], os.Getenv("CATALOG_DATABASE_URL"), os.Stdout) != nil {
		fmt.Fprintln(os.Stderr, "catalog style coverage unavailable")
		os.Exit(1)
	}
}
