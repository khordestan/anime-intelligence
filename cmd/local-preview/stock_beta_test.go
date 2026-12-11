package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/khordestan/anime-intelligence/internal/platform/catalogsync"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
	"github.com/khordestan/anime-intelligence/internal/testutil/mailbox"
)

type stockBetaOwner struct {
	Email, Password      string
	Numbers              []int
	Rating, SeasonRating int
	EntryID, Token       string
}

// This uses the stock API process (not the preview router or a seeded account).
// All application connections go to services created here on numeric loopback.
func TestStockPrivateBetaRehearsal(t *testing.T) {
	if os.Getenv("LOCAL_PREVIEW_INTEGRATION") != "1" {
		t.Skip("requires disposable PostgreSQL 17 tools")
	}
	t.Chdir("../..")
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	root := t.TempDir()
	api := filepath.Join(root, "stock-api")
	build := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", api, "./cmd/api")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build stock API: %v\n%s", err, output)
	}

	state, err := openRehearsal(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	apiListener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	apiAddr := apiListener.Addr().String()
	defer apiListener.Close()
	env := cleanEnv(root, apiAddr)
	noDatabase, cancelStartup := context.WithTimeout(ctx, 10*time.Second)
	missingDSN := exec.CommandContext(noDatabase, api)
	missingDSN.Dir = root
	missingDSN.Env = append(slices.Clone(env), "REQUIRE_POSTGRES=true", "HTTP_ADDR="+apiAddr)
	err = missingDSN.Run()
	cancelStartup()
	if rejected, ok := err.(*exec.ExitError); !ok || rejected.ExitCode() != 1 {
		t.Fatal("stock API did not fail closed without a database connection")
	}
	admin, curator, runtime, stopDB, err := startDatabase(ctx, root, env, state)
	if err != nil {
		t.Fatal(err)
	}
	defer stopDB()
	defer admin.Close(context.Background())
	defer curator.Close(context.Background())
	// No replica backed by the local preview is serving these requests.
	runtime.Close()

	reviewedAt := time.Now().UTC()
	if err := seedAcademyPreview(ctx, admin, curator, reviewedAt); err != nil {
		t.Fatal("seed the offline academy fixture:", err)
	}
	if err := seedLevelingCases(ctx, admin, curator, reviewedAt); err != nil {
		t.Fatal("seed the offline leveling fixtures:", err)
	}
	if err := seedNumberedSeasons(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the exact reviewed offline numbered seasons:", err)
	}
	if err := seedPreviewDanmachi(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the exact reviewed offline DanMachi editions:", err)
	}
	if err := seedPreviewDemonSlayer(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the exact reviewed Demon Slayer genres:", err)
	}
	if err := seedReviewedRecentFranchises(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the exact reviewed offline Fire Force and Dr. Stone editions:", err)
	}
	if err := seedReviewedDandadan(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the exact reviewed offline Dandadan editions:", err)
	}
	if err := seedReviewedJujutsuKaisen(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the exact reviewed offline Jujutsu Kaisen editions:", err)
	}
	if err := seedReviewedAlternateAdaptations(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the exact reviewed offline alternate adaptations:", err)
	}
	if err := seedReviewedEdgerunners(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the two reviewed offline Edgerunners installments:", err)
	}
	if err := seedReviewedSwordArtOnline(ctx, admin, reviewedAt); err != nil {
		t.Fatal(err)
	}

	if err := seedReviewedFantasy(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the reviewed fantasy franchises:", err)
	}
	if err := seedDoroRehearsal(ctx, admin, reviewedAt); err != nil {
		t.Fatal("seed the strictly reviewed, offline Dorohedoro sample:", err)
	}

	randomKey := func() string {
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			t.Fatal("could not generate disposable test credential")
		}
		return base64.StdEncoding.EncodeToString(key[:])
	}
	mailPassword, mailKey := randomKey(), randomKey()
	caFile := filepath.Join(root, "test-ca.pem")
	const senderUser = "stock-rehearsal"
	mail, err := mailbox.NewWithCAFile("127.0.0.1:0", "127.0.0.1:0", senderUser, mailPassword, mailKey, caFile)
	if err != nil {
		t.Fatal("could not start the synthetic loopback TLS mailbox")
	}
	defer mail.Close()

	pg := admin.Config()
	if pg.Host != "127.0.0.1" {
		t.Fatal("test database did not bind numeric loopback")
	}
	dsn := (&url.URL{
		Scheme: "postgres", Host: fmt.Sprintf("127.0.0.1:%d", pg.Port), Path: "/postgres",
		User: url.UserPassword("anime_runtime", state.keys.Runtime), RawQuery: "sslmode=disable&connect_timeout=2",
	}).String()
	const origin = "http://127.0.0.1:3000"
	env = append(env, "REQUIRE_POSTGRES=true", "DATABASE_URL="+dsn, "HTTP_ADDR="+apiAddr,
		"MAIL_SMTP_ADDR="+mail.SMTPAddress(), "MAIL_SMTP_USER="+senderUser, "MAIL_SMTP_PASSWORD="+mailPassword,
		"MAIL_FROM=sender@example.test", "PUBLIC_APP_ORIGIN="+origin, "MAIL_SMTP_CA_FILE="+caFile,
		"MAIL_OUTBOX_KEY="+randomKey())
	if err := apiListener.Close(); err != nil {
		t.Fatal("could not release reserved loopback API address")
	}
	base := "http://" + apiAddr
	start := func() func() {
		t.Helper()
		done, stop, err := startChild(root, env, api)
		if err != nil {
			t.Fatal("could not start stock API")
		}
		if err := waitHTTP(ctx, base+"/readyz", done); err != nil {
			stop()
			t.Fatal("stock PostgreSQL API did not reach readiness")
		}
		return stop
	}
	stopFirst := start()
	defer stopFirst()
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	defer client.CloseIdleConnections()

	call := func(method, path, token string, body any, status int, out any) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			buf, err := json.Marshal(body)
			if err != nil {
				t.Fatal("could not encode fixture request")
			}
			reader = bytes.NewReader(buf)
		}
		req, err := http.NewRequestWithContext(ctx, method, base+"/api/v1"+path, reader)
		if err != nil {
			t.Fatal("could not prepare loopback fixture request")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("stock API %s %s did not respond", method, path)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("stock API %s %s: got status %d, want %d", method, path, resp.StatusCode, status)
		}
		// Never log response bodies; some contain a test bearer.
		if out != nil && json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out) != nil {
			t.Fatalf("stock API %s %s did not return valid JSON", method, path)
		}
	}
	type capabilities struct {
		AuthenticationRequired           bool
		IdentityDeliveryAvailable        bool
		EmailVerificationRequired        bool
		AssistedCatalogAnalysisAvailable bool
	}
	var features capabilities
	call("GET", "", "", nil, 200, &features)
	if !features.AuthenticationRequired || !features.IdentityDeliveryAvailable || !features.EmailVerificationRequired || features.AssistedCatalogAnalysisAvailable {
		t.Fatal("stock app bypassed the auth or offline boundary")
	}
	call("GET", "/tracker", "", nil, 401, nil)

	season1, season2 := previewTitleID(doroProvider, "season-1").String(), previewTitleID(doroProvider, "season-2").String()
	var titles struct{ Items []store.Anime }
	call("GET", "/anime?q=Dorohedoro", "", nil, 200, &titles)
	if len(titles.Items) != 3 || !slices.ContainsFunc(titles.Items, func(a store.Anime) bool { return a.ID == season1 && a.EpisodeCountKnown && a.EpisodeCount == 12 }) ||
		!slices.ContainsFunc(titles.Items, func(a store.Anime) bool { return a.ID == season2 && a.EpisodeCountKnown && a.EpisodeCount == 11 }) {
		t.Fatal("stock catalog did not resolve the three separate exact installments")
	}
	var details store.CatalogDetails
	call("GET", "/anime/"+season2+"/details", "", nil, 200, &details)
	wantDate := store.CatalogConfirmedEpisodeDate{
		Number: 6, Date: "2026-04-22", Reference: "https://dorohedoro.net/news/news_20260428_01.html",
	}
	if details.Provider != doroProvider || details.SeasonNumber != 2 || len(details.ConfirmedEpisodeDates) != 11 ||
		!slices.Contains(details.ConfirmedEpisodeDates, wantDate) || len(details.Episodes) != 0 {
		t.Fatal("stock API dropped date attribution or mistook a day for a timed release")
	}

	verificationProof := func(email string) string {
		t.Helper()
		end := time.Now().Add(20 * time.Second)
		for time.Now().Before(end) && ctx.Err() == nil {
			for _, message := range mail.Messages() {
				if message.Recipient != email {
					continue
				}
				for _, field := range strings.Fields(message.Body) {
					if !strings.HasPrefix(field, origin+"/#") {
						continue
					}
					link, err := url.Parse(field)
					if err != nil {
						t.Fatal("could not parse synthetic verification link")
					}
					values, err := url.ParseQuery(link.Fragment)
					if err == nil && values.Get("action") == "verify-email" && len(values.Get("token")) == 43 {
						return values.Get("token")
					}
				}
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("the stock verifier did not deliver a proof through loopback TLS mail")
		return ""
	}

	owners := []stockBetaOwner{
		{Email: "stock-one@example.test", Password: randomKey(), Numbers: []int{1, 2, 4}, Rating: 4, SeasonRating: 2},
		{Email: "stock-two@example.test", Password: randomKey(), Numbers: []int{1, 3, 5, 6}, Rating: 2, SeasonRating: 5},
	}
	for i := range owners {
		o := &owners[i]
		var session postgres.Session
		call("POST", "/auth/register", "", map[string]string{"email": o.Email, "password": o.Password}, 201, &session)
		o.Token = session.Token
		if len(o.Token) != 43 || session.User.EmailVerified {
			t.Fatal("ordinary registration unexpectedly issued a verified session")
		}
		call("GET", "/tracker", o.Token, nil, 403, nil)
		call("POST", "/auth/email-verification/request", o.Token, nil, 202, nil)
		call("POST", "/auth/email-verification/confirm", "", map[string]string{"token": verificationProof(o.Email)}, 204, nil)
		var user postgres.User
		call("GET", "/auth/me", o.Token, nil, 200, &user)
		if user.Email != o.Email || !user.EmailVerified {
			t.Fatal("stock mail proof did not verify the exact account")
		}
		var entry store.Entry
		call("POST", "/tracker", o.Token, map[string]any{"animeId": season2, "watchStatus": "WATCHING", "episodesWatched": 0}, 201, &entry)
		o.EntryID = entry.ID
		call("PUT", "/tracker/"+o.EntryID+"/episodes", o.Token, map[string]any{"numbers": o.Numbers, "expectedCycle": 1}, 200, nil)
		call("PUT", "/ratings/"+season2, o.Token, map[string]int{"score": o.Rating}, 200, nil)
		call("PUT", "/tracker/"+o.EntryID+"/season-rating", o.Token, map[string]int{"score": o.SeasonRating, "expectedCycle": 1}, 200, nil)
	}
	if owners[0].EntryID == owners[1].EntryID {
		t.Fatal("distinct owners share the same private tracker identity")
	}
	call("PUT", "/follows/"+season1, owners[0].Token, map[string]string{"track": "SUB", "scope": "FRANCHISE"}, 204, nil)

	stopFirst()
	client.CloseIdleConnections()
	stoppedClient := &http.Client{Timeout: time.Second, Transport: client.Transport}
	if resp, err := stoppedClient.Get(base + "/readyz"); err == nil {
		resp.Body.Close()
		t.Fatal("the previous stock API was still reachable before restart")
	}
	stopSecond := start()
	defer stopSecond()

	for i, o := range owners {
		other := owners[1-i]
		call("GET", "/tracker/"+other.EntryID+"/episodes", o.Token, nil, 404, nil)
		call("PUT", "/tracker/"+other.EntryID+"/season-rating", o.Token, map[string]int{"score": 3, "expectedCycle": 1}, 404, nil)
	}
	for _, o := range owners {
		var library struct{ Items []store.Entry }
		call("GET", "/tracker", o.Token, nil, 200, &library)
		if len(library.Items) != 1 {
			t.Fatal("stock runtime restart lost or shared library entries")
		}
		e := library.Items[0]
		if e.ID != o.EntryID || e.AnimeID != season2 || e.Title != "Dorohedoro Season 2" ||
			e.EpisodesWatched != len(o.Numbers) || e.TotalEpisodes != 11 || !e.ExactProgress ||
			e.Rating != o.Rating || e.SeasonRating != o.SeasonRating {
			t.Fatal("stock restart did not preserve the owner's exact installment progress and ratings")
		}
		var exact struct{ Numbers []int }
		call("GET", "/tracker/"+o.EntryID+"/episodes", o.Token, nil, 200, &exact)
		if !slices.Equal(exact.Numbers, o.Numbers) {
			t.Fatal("stock runtime did not preserve the exact watched episode numbers")
		}

		// A historical calendar day is not an eligible release event,
		// including for a verified owner who follows the original series.
		var notified struct{ Items []json.RawMessage }
		call("GET", "/notifications", o.Token, nil, 200, &notified)
		if len(notified.Items) != 0 {
			t.Fatal("historical offline dates unexpectedly became notifications")
		}
	}
	var follow struct{ Track, Scope string }
	call("GET", "/follows/"+season1, owners[0].Token, nil, 200, &follow)
	if follow.Track != "SUB" || follow.Scope != "FRANCHISE" {
		t.Fatal("stock restart lost the owner's franchise follow scope")
	}
	call("GET", "/follows/"+season1, owners[1].Token, nil, 404, nil)

	// A separate fictional franchise proves the positive path without
	// converting a publisher's historical day into an eligible event.
	var unexpected int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM airing_schedule) + (SELECT count(*) FROM domain_events)
	    + (SELECT count(*) FROM notifications) + (SELECT count(*) FROM release_email_jobs)
	    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&unexpected); err != nil || unexpected != 0 {
		t.Fatal("historical offline dates unexpectedly produced schedules, jobs, events, or notifications")
	}
	baseline := time.Now().UTC().Truncate(time.Microsecond)
	if err := seedNewPreviewSnapshot(ctx, admin, previewRelease(baseline, false), baseline,
		"Offline fictional stock rehearsal", "https://example.test/stock-rehearsal", 0); err != nil {
		t.Fatal("could not prepare the fictional stock release baseline")
	}
	sample1, sample2 := previewTitleID(demoProvider, "one").String(), previewTitleID(demoProvider, "two").String()
	for i, o := range owners {
		call("POST", "/tracker", o.Token, map[string]any{"animeId": sample1, "watchStatus": "COMPLETED", "episodesWatched": 3}, 201, nil)
		call("PUT", "/follows/"+sample1, o.Token, map[string]string{"track": "SUB", "scope": []string{"FRANCHISE", "ANIME"}[i]}, 204, nil)
		var before struct{ Items []postgres.Notification }
		call("GET", "/notifications", o.Token, nil, 200, &before)
		if len(before.Items) != 0 {
			t.Fatal("the fictional baseline unexpectedly generated a notification")
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	release := previewRelease(now, true)
	result, err := catalogsync.Import(ctx, admin, release, now)
	if err != nil || result.ReleaseEvents != 1 {
		t.Fatal("explicit synthetic confirmation did not record exactly one release event")
	}
	notices := func(owner stockBetaOwner) []postgres.Notification {
		t.Helper()
		var result struct{ Items []postgres.Notification }
		call("GET", "/notifications", owner.Token, nil, 200, &result)
		return result.Items
	}
	checkRelease := func(n []postgres.Notification) {
		t.Helper()
		if len(n) != 1 || n[0].ID == "" || n[0].AnimeID != sample2 ||
			n[0].AnimeTitle != "Local Preview: Sample Season 2" || n[0].Title != "New episode released" ||
			n[0].Body != "Local Preview: Sample Season 2 · Episode 1 (SUB)" || n[0].ReadAt != nil {
			t.Fatal("wrong fictional notification: expected one unread exact season, episode, and track")
		}
	}
	initial := notices(owners[0])
	checkRelease(initial)
	if len(notices(owners[1])) != 0 {
		t.Fatal("season-only follower received the sequel alert")
	}
	call("PATCH", "/notifications/"+initial[0].ID+"/read", owners[1].Token, nil, 404, nil)
	if _, err := catalogsync.Import(ctx, admin, release, now); !errors.Is(err, catalogsync.ErrStale) {
		t.Fatal("the already-accepted fictional observation was not rejected as stale")
	}
	release.ObservedAt = time.Now().UTC().Truncate(time.Microsecond)
	result, err = catalogsync.Import(ctx, admin, release, release.ObservedAt)
	if err != nil || result.ReleaseEvents != 0 {
		t.Fatal("a newer observation of the same fictional release did not import idempotently")
	}

	stopSecond()
	client.CloseIdleConnections()
	stopThird := start()
	defer stopThird()
	retained := notices(owners[0])
	checkRelease(retained)
	if retained[0].ID != initial[0].ID || len(notices(owners[1])) != 0 {
		t.Fatal("stock restart or rejected cross-owner read changed the original notification")
	}

	var events, inApp, outbound int
	if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM domain_events),
	    (SELECT count(*) FROM notifications),
	    (SELECT count(*) FROM release_email_jobs) + (SELECT count(*) FROM release_push_subscriptions)
	    + (SELECT count(*) FROM catalog_fetch_jobs)`).Scan(&events, &inApp, &outbound); err != nil || events != 1 || inApp != 1 || outbound != 0 {
		t.Fatal("fictional rehearsal must produce exactly one event and one in-app notice, with zero outbound jobs")
	}
	var stopCorrected func()
	defer func() {
		if stopCorrected != nil {
			stopCorrected()
		}
	}()
	correct := func() time.Time {
		// Read status belongs to the original owner's existing history row.
		call("PATCH", "/notifications/"+retained[0].ID+"/read", owners[0].Token, nil, 204, nil)
		read := notices(owners[0])
		if len(read) != 1 || read[0].ReadAt == nil || read[0].Retracted {
			t.Fatal("the already-read original must still exist before review")
		}

		revised := now.Add(-time.Minute)
		corrected := previewRelease(revised, true)
		corrected.ObservedAt = time.Now().UTC().Truncate(time.Microsecond)
		imported, err := catalogsync.Import(ctx, admin, corrected, corrected.ObservedAt)
		if err != nil || imported.ScheduleRevisions != 1 || imported.ReleaseEvents != 0 {
			t.Fatalf("the revised fixture must add one revision, not another release: %+v %v", imported, err)
		}
		recordStockReleaseRetraction(ctx, t, admin, randomKey(), sample2, now, revised)
		if _, err := catalogsync.Import(ctx, admin, corrected, corrected.ObservedAt); !errors.Is(err, catalogsync.ErrStale) {
			t.Fatal("the same reviewed correction observation was not rejected as stale")
		}
		corrected.ObservedAt = time.Now().UTC().Truncate(time.Microsecond)
		imported, err = catalogsync.Import(ctx, admin, corrected, corrected.ObservedAt)
		if err != nil || imported.ReleaseEvents != 0 {
			t.Fatal("a fresh observation of the corrected release created another event")
		}

		stopThird()
		client.CloseIdleConnections()
		stopCorrected = start()
		after := notices(owners[0])
		if len(after) != 1 || after[0].ID != read[0].ID || !after[0].Retracted ||
			after[0].ReadAt == nil || !after[0].ReadAt.Equal(*read[0].ReadAt) ||
			after[0].Body != read[0].Body || after[0].AnimeID != sample2 ||
			after[0].Provider != demoProvider || after[0].RevisedReleaseAt == nil ||
			!after[0].RevisedReleaseAt.Equal(revised) {
			t.Fatal("after restart, the reviewed correction did not preserve the exact owner's history")
		}
		if len(notices(owners[1])) != 0 {
			t.Fatal("the season-only owner received someone else's corrected history")
		}
		call("PATCH", "/notifications/"+after[0].ID+"/read", owners[1].Token, nil, 404, nil)
		if err := admin.QueryRow(ctx, `SELECT (SELECT count(*) FROM domain_events WHERE event_type='EPISODE_RELEASED'),
		    (SELECT count(*) FROM domain_events WHERE event_type='EPISODE_RELEASE_RETRACTED'),
		    (SELECT count(*) FROM notifications), (SELECT count(*) FROM release_email_jobs)
		    + (SELECT count(*) FROM release_push_subscriptions) + (SELECT count(*) FROM catalog_fetch_jobs)`).
			Scan(&events, &unexpected, &inApp, &outbound); err != nil || events != 1 || unexpected != 1 || inApp != 1 || outbound != 0 {
			t.Fatal("review must leave one original event, one retraction and one in-app history row, without outbound jobs")
		}
		t.Log("stock API: reviewed correction preserves the private read history and emits no new notice")
		return revised
	}
	var stopAfterDeletion func()
	defer func() {
		if stopAfterDeletion != nil {
			stopAfterDeletion()
		}
	}()
	lifecycle := func(erase func()) {
		checkStockBetaAccountLifecycle(ctx, t, admin, owners, season2, call, erase, func() {
			stopCorrected()
			client.CloseIdleConnections()
			stopAfterDeletion = start()
		})
	}
	if os.Getenv("STOCK_BETA_BROWSER") == "1" {
		checkStockBetaDashboard(ctx, t, root, apiAddr, owners, correct, lifecycle)
	} else {
		correct()
		lifecycle(func() {
			call("DELETE", "/auth/account", owners[0].Token, map[string]string{"password": owners[0].Password}, 204, nil)
		})
	}
	if len(mail.Messages()) != len(owners) {
		t.Fatal("rehearsal delivered mail other than the two synthetic identity proofs")
	}
}

// Use the deployable reviewer role, not the database owner, for candidate
// discovery and the digest-bound review on the disposable database.
func recordStockReleaseRetraction(ctx context.Context, t *testing.T, admin *pgx.Conn, password, animeID string, published, revised time.Time) {
	t.Helper()
	grants, err := os.ReadFile(filepath.Join("deployments", "catalog-merge-reviewer-role.sql"))
	if err != nil {
		t.Fatal("could not load reviewer grants")
	}
	if _, err := admin.Exec(ctx, string(grants)); err != nil {
		t.Fatal("could not provision the restricted release reviewer")
	}
	if _, err := admin.Exec(ctx, "ALTER ROLE anime_catalog_merge_reviewer PASSWORD '"+password+"'"); err != nil {
		t.Fatal("could not set the disposable reviewer password")
	}
	config := admin.Config().Copy()
	config.User, config.Password = "anime_catalog_merge_reviewer", password
	reviewer, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal("could not connect with the disposable reviewer role")
	}
	defer reviewer.Close(context.Background())
	var eventID, revisionID, provider, track string
	var first, second time.Time
	var number int
	var pending bool
	if err := reviewer.QueryRow(ctx, `SELECT event_id::text,revision_id::text,provider,
		episode_number,release_track,published_at,revised_release_at,pending_delivery
		FROM public.list_episode_release_retraction_candidates($1,NULL)`, animeID).
		Scan(&eventID, &revisionID, &provider, &number, &track, &first, &second, &pending); err != nil ||
		provider != demoProvider || number != 1 || track != "SUB" || !first.Equal(published) || !second.Equal(revised) || pending {
		t.Fatalf("restricted review did not return the exact contradictory synthetic episode: %v", err)
	}
	const reference = "https://example.test/stock-rehearsal/review"
	review := func(expected string, apply bool) (string, *string, error) {
		var digest string
		var id *string
		err := reviewer.QueryRow(ctx, `SELECT review_digest,retraction_id::text
			FROM public.review_episode_release_retraction($1,$2,$3,$4,$5)`,
			eventID, revisionID, reference, expected, apply).Scan(&digest, &id)
		return digest, id, err
	}
	digest, id, err := review("", false)
	if err != nil || len(digest) != 64 || id != nil {
		t.Fatalf("restricted review preview did not return an unapplied digest: %v", err)
	}
	_, id, err = review(digest, true)
	if err != nil || id == nil {
		t.Fatalf("restricted digest-bound correction could not be recorded: %v", err)
	}
	_, duplicate, err := review(digest, true)
	if err != nil || duplicate == nil || *duplicate != *id {
		t.Fatal("review replay did not return the prior correction")
	}
}

// The dashboard is built from staged inputs in a private temporary directory;
// it cannot pick up a .env file or the signed-in state of another browser.
func checkStockBetaDashboard(ctx context.Context, t *testing.T, root, apiAddr string, owners []stockBetaOwner, correct func() time.Time, lifecycle func(func())) {
	t.Helper()
	loopback, err := net.Listen("tcp4", "127.0.0.1:3000")
	if err != nil {
		t.Fatal("stock dashboard needs an unused loopback port 3000")
	}
	defer loopback.Close()
	webEnv := cleanEnv(root, apiAddr)
	options, err := (npmInstall{cache: os.Getenv("STOCK_BETA_NPM_CACHE")}).resolve(root)
	if err != nil {
		t.Fatal(err)
	}
	web, err := prepareDashboard(ctx, root, webEnv, options)
	if err != nil {
		t.Fatal(err)
	}
	if err := loopback.Close(); err != nil {
		t.Fatal("could not release the reserved stock dashboard port")
	}
	// The stock API permits the default development dashboard origin only.
	done, stop, err := startChild(web, webEnv, "node", filepath.Join("node_modules", "next", "dist", "bin", "next"),
		"start", "--hostname", "127.0.0.1", "--port", "3000")
	if err != nil {
		t.Fatal("could not start the stock loopback dashboard")
	}
	defer stop()
	if err := waitHTTP(ctx, "http://127.0.0.1:3000/", done); err != nil {
		t.Fatal("the stock dashboard did not reach loopback readiness")
	}
	run := func(revised string, verifyAccountLifecycle bool) {
		type browserOwner struct {
			Email, Password                string
			Numbers                        []int
			Episodes, Rating, SeasonRating int
			ExpectsRelease                 bool
		}
		input := struct {
			APIAddress             string
			Owners                 []browserOwner
			RevisedReleaseAt       string
			VerifyAccountLifecycle bool
		}{APIAddress: apiAddr, RevisedReleaseAt: revised, VerifyAccountLifecycle: verifyAccountLifecycle}
		for i, o := range owners {
			input.Owners = append(input.Owners, browserOwner{
				Email: o.Email, Password: o.Password, Numbers: o.Numbers, Episodes: len(o.Numbers),
				Rating: o.Rating, SeasonRating: o.SeasonRating, ExpectsRelease: i == 0,
			})
		}
		data, err := json.Marshal(input)
		if err != nil {
			t.Fatal("could not prepare isolated dashboard fixture")
		}
		node := exec.CommandContext(ctx, "node", filepath.Join("web", "acceptance", "stock-beta.mjs"))
		node.Env = cleanEnv(root, apiAddr)
		// Give Playwright only explicitly selected browser paths. The executable
		// uses a clean temporary profile; no user Chrome state is accessible.
		for _, key := range []string{"PLAYWRIGHT_BROWSERS_PATH", "PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH"} {
			if value := os.Getenv(key); value != "" {
				node.Env = append(node.Env, key+"="+value)
			}
		}
		node.Stdin = bytes.NewReader(data)
		// Assertion details, screenshots and browser credentials are not persisted.
		output, err := node.Output()
		report := strings.TrimSpace(string(output))
		if err != nil {
			switch report {
			case "Stock beta browser failed: sign-in", "Stock beta browser failed: private library",
				"Stock beta browser failed: reviewed DanMachi continuity", "Stock beta browser failed: reviewed numbered seasons",
				"Stock beta browser failed: exact library release settings", "Stock beta browser failed: reviewed genre edition filtering", "Stock beta browser failed: reviewed Edgerunners batch dates",
				"Stock beta browser failed: collapsed unread summary", "Stock beta browser failed: reviewed Fire Force and Dr. Stone", "Stock beta browser failed: year-only Dandadan plan",
				"Stock beta browser failed: exact Jujutsu Kaisen season and film editions", "Stock beta browser failed: separate alternate adaptations", "Stock beta browser failed: Sword Art Online season parts and separate films",
				"Stock beta browser failed: cited catalog", "Stock beta browser failed: private alerts",
				"Stock beta browser failed: reviewed correction", "Stock beta browser failed: reviewed correction timestamp",
				"Stock beta browser failed: reviewed correction read status",
				"Stock beta browser failed: private account export", "Stock beta browser failed: synthetic account deletion":
				t.Fatal(report)
			default:
				t.Fatal("isolated Chromium did not complete verification")
			}
		}
		if report != "Stock beta browser verified" {
			t.Fatal("isolated Chromium did not report completed checks")
		}
	}
	run("", false)
	revised := correct().Format(time.RFC3339Nano)
	lifecycle(func() { run(revised, true) })
	t.Log("stock dashboard: separate progress, attributed dates, immediate collapsed unread totals for both owners, corrected private alerts, both exports and one synthetic account deletion; DanMachi season chain and separate Sword Oratoria verified; Wistoria season-local finale and Mashle premiere plan distinguished; exact library release shortcuts made no follow writes; reviewed genre and format isolate the Mugen Train film from the seven-episode TV arc; bilingual film question shows 2020 on the film and withholds 2021 on the TV arc; both Edgerunners installments show ten cited historical days with no time, track, or schedule; named Edgerunners 2 question withholds 2022 and answers 2026 on the exact edition; linked Fire Force and Dr. Stone seasons, the separate Ryusui special and undated Terraforming verified; bilingual edition scope withholds wrong season and part answers; Dandadan 12/12 and cited 2027 year-only plan without an episode schedule; Jujutsu Kaisen 24/23/12, distinct undated Season 4 and the separate 2021 film; Hunter 62/148 and Fullmetal 51/64 are alternatives, not sequels; exact TV episode-total citations, no count citation for films or unknown totals; Sword Art Online 25/24/24/23, separate Alicization parts and Progressive theatrical branch; Overlord four 13-episode seasons and three distinct films, and The Eminence in Shadow 20/12 with a cited month-only sequel film plan and no episode release")
}
