// local-preview runs a disposable, loopback-only rehearsal. It never uses an
// existing database, mailbox, user record, live feed or assisted AI provider.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

const defaultAPIPort = 8080
const defaultDashboardPort = 3000
const previewEmail = "preview@example.test"
const secondEmail = "preview-second@example.test"

type previewUpgrade string

const (
	noPreviewUpgrade        previewUpgrade = ""
	titanPreviewUpgrade     previewUpgrade = "add-reviewed-titan"
	titanFinalUpgrade       previewUpgrade = "add-reviewed-titan-finale"
	continuationUpgrade     previewUpgrade = "add-reviewed-continuations"
	filmPreviewUpgrade      previewUpgrade = "add-reviewed-films"
	broadcastPreviewUpgrade previewUpgrade = "add-reviewed-broadcast-catalog"
	refreshPreviewUpgrade   previewUpgrade = "refresh-reviewed-catalog"
	broadcasterUpgrade      previewUpgrade = "add-reviewed-broadcaster-editions"
	danmachiUpgrade         previewUpgrade = "add-reviewed-danmachi"
	tvGenreUpgrade          previewUpgrade = "add-reviewed-tv-genres"
	returningIsekaiUpgrade  previewUpgrade = "add-reviewed-returning-isekai"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// pgx also supports libpq's environment variables. This isolated child
	// process must not consult even a local PGSERVICEFILE or PGOPTIONS.
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "PG") {
			_ = os.Unsetenv(key)
		}
	}
	stateDir := flag.String("rehearsal-state", "", "Retain only synthetic rehearsal data in this private directory (optional)")
	apiPort := flag.Int("api-port", defaultAPIPort, "Local API TCP port (loopback only)")
	dashboardPort := flag.Int("dashboard-port", defaultDashboardPort, "Local dashboard TCP port (loopback only)")
	addReviewedTitan := flag.Bool("add-reviewed-titan", false, "Add the three reviewed Attack on Titan seasons to a retained synthetic rehearsal")
	addTitanFinale := flag.Bool(string(titanFinalUpgrade), false, "Add four reviewed Attack on Titan finale editions to an existing synthetic rehearsal")
	addReviewedContinuations := flag.Bool(string(continuationUpgrade), false, "Add six reviewed TV continuations to a retained synthetic rehearsal")
	addReviewedFilms := flag.Bool(string(filmPreviewUpgrade), false, "Add ten reviewed Studio Ghibli films to a retained synthetic rehearsal")
	addReviewedBroadcast := flag.Bool(string(broadcastPreviewUpgrade), false, "Add five reviewed Frieren and Black Clover installments to a retained synthetic rehearsal")
	refreshReviewed := flag.Bool(string(refreshPreviewUpgrade), false, "Add missing bundled reviewed broadcast, film, and TV packs to an existing rehearsal")
	addBroadcaster := flag.Bool(string(broadcasterUpgrade), false, "Add reviewed broadcaster editions to an existing synthetic rehearsal")
	addDanmachi := flag.Bool(string(danmachiUpgrade), false, "Add reviewed DanMachi seasons and the side story to an existing synthetic rehearsal")
	addTVGenres := flag.Bool(string(tvGenreUpgrade), false, "Add thirteen bundled TV genre reviews to an exact existing synthetic rehearsal")
	addReturningIsekai := flag.Bool(string(returningIsekaiUpgrade), false, "Add reviewed Shield Hero and Mushoku Tensei editions to an existing synthetic rehearsal")
	npmCache := flag.String("npm-cache", "", "Reuse package downloads from this existing private directory (optional)")
	npmOffline := flag.Bool("npm-offline", false, "Install from the selected npm cache without registry access")
	check := flag.Bool("check", false, "Check local tool prerequisites without starting a preview")
	auditCatalog := flag.Bool("audit-catalog", false, "Audit the running local preview's public catalog without starting a preview")
	auditReviewedCohort := flag.Bool("audit-reviewed-cohort", false, "Verify the running local preview against the frozen offline acceptance cohort")
	expectCatalogEditions := flag.Int("expect-catalog-editions", 0, "In audit mode, require this exact nonzero edition count when supplied")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected local-preview argument")
		os.Exit(2)
	}
	if *auditReviewedCohort {
		valid := true
		flag.Visit(func(f *flag.Flag) {
			valid = valid && (f.Name == "audit-reviewed-cohort" || f.Name == "api-port")
		})
		if !valid {
			fmt.Fprintln(os.Stderr, "-audit-reviewed-cohort accepts only -api-port")
			os.Exit(2)
		}
		if err := auditPreviewCohort(ctx, os.Stdout, *apiPort); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if *auditCatalog {
		valid := true
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "audit-catalog", "api-port":
			case "expect-catalog-editions":
				valid = valid && *expectCatalogEditions > 0
			default:
				valid = false
			}
		})
		if !valid {
			fmt.Fprintln(os.Stderr, "-audit-catalog accepts only -api-port and a positive -expect-catalog-editions")
			os.Exit(2)
		}
		if err := auditPreviewCatalog(ctx, os.Stdout, *apiPort, *expectCatalogEditions); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	countWithoutAudit := false
	flag.Visit(func(f *flag.Flag) { countWithoutAudit = countWithoutAudit || f.Name == "expect-catalog-editions" })
	if countWithoutAudit {
		fmt.Fprintln(os.Stderr, "-expect-catalog-editions requires -audit-catalog")
		os.Exit(2)
	}
	if *check {
		if flag.NFlag() != 1 {
			fmt.Fprintln(os.Stderr, "-check must be used on its own")
			os.Exit(2)
		}
		if err := checkPreviewPrerequisites(ctx); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("Local preview tool prerequisites passed. No preview was started.")
		return
	}
	upgrade, err := selectedPreviewUpgrade(*addReviewedTitan, *addReviewedContinuations, *addReviewedFilms, *addReviewedBroadcast, *refreshReviewed, *addTitanFinale, *addBroadcaster,
		previewUpgradeFlag{*addDanmachi, danmachiUpgrade}, previewUpgradeFlag{*addTVGenres, tvGenreUpgrade}, previewUpgradeFlag{*addReturningIsekai, returningIsekaiUpgrade})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := run(ctx, os.Stdin, os.Stdout, *stateDir, *apiPort, *dashboardPort, upgrade, npmInstall{cache: *npmCache, offline: *npmOffline}); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type previewUpgradeFlag struct {
	set     bool
	upgrade previewUpgrade
}

func selectedPreviewUpgrade(titan, continuations, films, broadcast, refresh, titanFinale, broadcaster bool, other ...previewUpgradeFlag) (previewUpgrade, error) {
	selected := noPreviewUpgrade
	options := append([]previewUpgradeFlag{
		{titan, titanPreviewUpgrade}, {continuations, continuationUpgrade}, {films, filmPreviewUpgrade},
		{broadcast, broadcastPreviewUpgrade}, {refresh, refreshPreviewUpgrade}, {titanFinale, titanFinalUpgrade},
		{broadcaster, broadcasterUpgrade},
	}, other...)
	for _, option := range options {
		if !option.set {
			continue
		}
		if selected != noPreviewUpgrade {
			return noPreviewUpgrade, errors.New("select only one reviewed catalog update per run")
		}
		selected = option.upgrade
	}
	return selected, nil
}

func run(ctx context.Context, input io.Reader, output io.Writer, stateDir string, apiPort, dashboardPort int, upgrade previewUpgrade, npmOpts npmInstall) error {
	if upgrade != noPreviewUpgrade && stateDir == "" {
		return fmt.Errorf("-%s requires -rehearsal-state", upgrade)
	}
	if apiPort < 1024 || apiPort > 65535 || dashboardPort < 1024 || dashboardPort > 65535 || apiPort == dashboardPort {
		return errors.New("choose two different local preview ports between 1024 and 65535")
	}
	apiAddr := fmt.Sprintf("127.0.0.1:%d", apiPort)
	webAddr := fmt.Sprintf("127.0.0.1:%d", dashboardPort)
	if err := checkPreviewPrerequisites(ctx); err != nil {
		return err
	}
	npmOpts, err := npmOpts.resolve(stateDir)
	if err != nil {
		return err
	}
	apiListener, err := net.Listen("tcp4", apiAddr)
	if err != nil {
		return fmt.Errorf("could not reserve local API port %d; choose a different -api-port", apiPort)
	}
	defer apiListener.Close()
	webListener, err := net.Listen("tcp4", webAddr)
	if err != nil {
		return fmt.Errorf("could not reserve local dashboard port %d; choose a different -dashboard-port", dashboardPort)
	}
	defer webListener.Close()
	dir, err := os.MkdirTemp("", "anime-local-preview-")
	if err != nil {
		return errors.New("could not create disposable workspace")
	}
	defer os.RemoveAll(dir)
	env := cleanEnv(dir, apiAddr)
	fmt.Fprintln(output, "Preparing the local dashboard (installs the pinned npm dependencies)…")
	web, err := prepareDashboard(ctx, dir, previewDashboardEnv(env, stateDir != ""), npmOpts)
	if err != nil {
		return err
	}

	// A temporary dashboard install or build failure must not create or
	// lock the retained rehearsal. Touch it only once the dashboard is ready.
	state, err := openRehearsalState(dir, stateDir, upgrade == broadcastPreviewUpgrade || upgrade == refreshPreviewUpgrade || upgrade == titanFinalUpgrade || upgrade == broadcasterUpgrade || upgrade == danmachiUpgrade || upgrade == tvGenreUpgrade || upgrade == returningIsekaiUpgrade)
	if err != nil {
		return err
	}
	defer state.close()

	fmt.Fprintln(output, "Starting the local PostgreSQL 17 database on loopback…")
	admin, curator, database, stopDatabase, err := startDatabase(ctx, dir, env, state)
	if err != nil {
		return err
	}
	defer stopDatabase()
	defer admin.Close(context.Background())
	defer curator.Close(context.Background())
	defer database.Close()

	if state.fresh {
		if err := seedPreviewCatalog(ctx, admin, curator, time.Now().UTC()); err != nil {
			return err
		}
		if err := createSyntheticAccount(ctx, database, previewEmail, state.keys.First); err != nil {
			return err
		}
		if state.keep {
			if err := createSyntheticAccount(ctx, database, secondEmail, state.keys.Second); err != nil {
				return err
			}
			if err := state.finish(); err != nil {
				return err
			}
		}
	} else if upgrade == titanPreviewUpgrade {
		added, err := seedTitanSeasons(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added {
			fmt.Fprintln(output, "Added the reviewed Attack on Titan seasons. Existing accounts, progress and follows were kept.")
		} else {
			fmt.Fprintln(output, "The reviewed Attack on Titan seasons are already present; no catalog changes were made.")
		}
	} else if upgrade == titanFinalUpgrade {
		added, err := seedTitanFinalSeasons(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added {
			fmt.Fprintln(output, "Added four reviewed Attack on Titan finale editions. Existing accounts, progress and follows were kept.")
		} else {
			fmt.Fprintln(output, "The reviewed Attack on Titan finale editions are already present; no catalog changes were made.")
		}
	} else if upgrade == continuationUpgrade {
		added, err := addProgressionContinuations(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added {
			fmt.Fprintln(output, "Added six reviewed TV continuations. Existing accounts, progress and follows were kept.")
		} else {
			fmt.Fprintln(output, "The six reviewed TV continuations are already present; no catalog changes were made.")
		}
	} else if upgrade == broadcastPreviewUpgrade {
		added, err := addPreviewBroadcastCatalog(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added > 0 {
			fmt.Fprintf(output, "Added %d reviewed Frieren and Black Clover installments. Existing accounts, progress and follows were kept.\n", added)
		} else {
			fmt.Fprintln(output, "The reviewed Frieren and Black Clover installments are already present; no catalog changes were made.")
		}
	} else if upgrade == broadcasterUpgrade {
		added, err := addPreviewBroadcasterEditions(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added > 0 {
			fmt.Fprintf(output, "Added %d reviewed broadcaster editions. Existing accounts, progress and follows were kept.\n", added)
		} else {
			fmt.Fprintln(output, "The reviewed broadcaster editions are already present; no catalog changes were made.")
		}
	} else if upgrade == danmachiUpgrade {
		added, err := addPreviewDanmachi(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added {
			fmt.Fprintln(output, "Added six reviewed DanMachi editions. Existing accounts, progress and follows were kept.")
		} else {
			fmt.Fprintln(output, "The six reviewed DanMachi editions are already present; no catalog changes were made.")
		}
	} else if upgrade == tvGenreUpgrade {
		added, err := addRetainedPreviewTVGenres(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added > 0 {
			fmt.Fprintf(output, "Added reviewed genres to %d existing TV editions. Existing accounts, progress and follows were kept.\n", added)
		} else {
			fmt.Fprintln(output, "The reviewed TV genres are already present; no catalog changes were made.")
		}
	} else if upgrade == returningIsekaiUpgrade {
		added, err := addReturningIsekaiCatalog(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added > 0 {
			fmt.Fprintf(output, "Added %d reviewed Shield Hero and Mushoku Tensei editions. Existing accounts, progress and follows were kept.\n", added)
		} else {
			fmt.Fprintln(output, "The reviewed Shield Hero and Mushoku Tensei editions are already present; no catalog changes were made.")
		}
	} else if upgrade == refreshPreviewUpgrade {
		added, err := refreshPreviewCatalog(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added > 0 {
			fmt.Fprintf(output, "Added %d reviewed catalog records. Existing accounts, progress and follows were kept.\n", added)
		} else {
			fmt.Fprintln(output, "The reviewed catalog packs are already present; no catalog changes were made.")
		}
	} else if upgrade == filmPreviewUpgrade {
		added, err := addPreviewFilms(ctx, admin, time.Now().UTC())
		if err != nil {
			return err
		}
		if added {
			fmt.Fprintln(output, "Added ten reviewed Studio Ghibli films. Existing accounts, progress and follows were kept.")
		} else {
			fmt.Fprintln(output, "The ten reviewed Studio Ghibli films are already present; no catalog changes were made.")
		}
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &http.Server{Handler: httpapi.NewLocalPreviewRouter(logger, database, uint16(dashboardPort)), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second}
	apiDone := make(chan error, 1)
	go func() { apiDone <- server.Serve(apiListener) }()
	defer func() {
		wait, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(wait)
	}()
	_ = webListener.Close()
	webDone, stopWeb, err := startChild(web, env, "node", filepath.Join("node_modules", "next", "dist", "bin", "next"), "start", "--hostname", "127.0.0.1", "--port", fmt.Sprint(dashboardPort))
	if err != nil {
		return errors.New("could not start the dashboard")
	}
	defer stopWeb()
	if err := waitHTTP(ctx, "http://"+webAddr+"/", webDone); err != nil {
		return err
	}

	fmt.Fprintf(output, "\nLocal preview ready: http://%s\n", webAddr)
	if state.keep {
		fmt.Fprintf(output, "Synthetic sign-in details: %s\n", filepath.Join(state.root, rehearsalAccounts))
		fmt.Fprintln(output, "Use synthetic data only. Ctrl-C stops the rehearsal and keeps its progress.")
	} else {
		fmt.Fprintf(output, "Sign in: %s\nDisposable password: %s\n", previewEmail, state.keys.First)
		fmt.Fprintln(output, "Use synthetic data only. Ctrl-C stops the preview and discards all of its changes.")
	}
	fmt.Fprintln(output, "To test an alert: open Local Preview: Sample Season 1 in the catalog, choose Release settings, follow it on SUB with All linked seasons and films, then type release here and press Enter.")
	commands := make(chan string)
	go func() {
		reader := bufio.NewScanner(input)
		for reader.Scan() {
			select {
			case commands <- strings.TrimSpace(reader.Text()):
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-apiDone:
			return errors.New("local API stopped")
		case <-webDone:
			return errors.New("local dashboard stopped")
		case command := <-commands:
			if command != "release" {
				fmt.Fprintln(output, "Type release to simulate the sample episode.")
				continue
			}
			now := time.Now().UTC().Truncate(time.Microsecond)
			result, err := catalogsync.Import(ctx, admin, previewRelease(now, true), now)
			if err != nil {
				return errors.New("could not simulate the sample release")
			}
			if result.ReleaseEvents == 0 {
				fmt.Fprintln(output, "The sample episode was already confirmed; no duplicate event was created.")
				continue
			}
			fmt.Fprintln(output, "Simulated Season 2, episode 1 (SUB). Choose Refresh alerts in the dashboard to check the in-app alert.")
		}
	}
}

func createSyntheticAccount(ctx context.Context, database *postgres.DB, email, password string) error {
	s, err := database.Register(ctx, email, password)
	if err != nil {
		return errors.New("could not create the synthetic preview account")
	}
	proof, err := database.IssueEmailVerification(ctx, s.Token)
	if err != nil || proof == nil || database.VerifyEmail(ctx, proof.Token) != nil || database.Logout(ctx, s.Token) != nil {
		return errors.New("could not complete the synthetic ownership challenge")
	}
	return nil
}

func randomToken() string {
	// Go 1.26's crypto/rand.Read never returns an error.
	var secret [24]byte
	_, _ = rand.Read(secret[:])
	return hex.EncodeToString(secret[:])
}
