package shoboi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

var lookupWindow = LookupWindow{"2026-01-20", "2026-01-24"}

func lookupResponse(status int, content string) *http.Response {
	return &http.Response{StatusCode: status,
		Header: http.Header{"Content-Type": {"text/xml; charset=UTF-8"}}, Body: io.NopCloser(strings.NewReader(content))}
}

func TestFetchReviewReusesPersistedObservationAcrossInvocations(t *testing.T) {
	dir := t.TempDir()
	now := observed
	clock := func() time.Time { return now }
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "cal.syoboi.jp" ||
			r.URL.Path != "/db.php" || q.Get("Command") != "ProgLookup" ||
			q.Get("TID") != "99000" || q.Get("ChID") != "900" ||
			q.Get("StTime") != "20260120_000000-20260124_000000" ||
			q.Get("Fields") != "PID,TID,ChID,Count,Revision,Flag,Deleted,StTime,EdTime" ||
			q.Has("Count") || len(q) != 5 || r.UserAgent() != programAgent || r.Header.Get("Accept-Encoding") != "identity" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		resp := lookupResponse(200, xmlResponse(200, row(1, 99000, 900, 29, 1, 2, 0, "2026-01-21 00:01:00")))
		resp.Header.Set("Cache-Control", "public, max-age=3600")
		resp.Header.Set("Age", "1800")
		resp.Header.Set("Vary", "Accept-Encoding, User-Agent")
		return resp, nil
	})
	first, err := fetchReview(context.Background(), dir, mapping, lookupWindow, clock, transport)
	if err != nil || first.Cached || !first.Snapshot.ObservedAt.Equal(observed) || !ScheduleOnly(first.Snapshot) {
		t.Fatalf("initial request: %+v %v", first, err)
	}
	if e := first.Snapshot.Titles[0].Episodes[0]; e.Number != 1 || e.ScheduledAt.Format(time.RFC3339) != "2026-01-20T15:01:00Z" {
		t.Fatalf("incorrect canonical observation: %+v", e)
	}
	now = now.Add(29 * time.Minute)
	withoutNetwork := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("fresh on-disk observation caused another request")
		return nil, errors.New("unexpected network")
	})
	cached, err := fetchReview(context.Background(), dir, mapping, lookupWindow, clock, withoutNetwork)
	if err != nil || !cached.Cached || !cached.Snapshot.ObservedAt.Equal(observed) {
		t.Fatalf("replayed observation: %+v %v", cached, err)
	}
	now = now.Add(time.Minute)
	next, err := fetchReview(context.Background(), dir, mapping, lookupWindow, clock, transport)
	if err != nil || next.Cached || !next.Snapshot.ObservedAt.Equal(now) {
		t.Fatalf("expired observation: %+v %v", next, err)
	}
}

func TestFetchReviewHonorsPersistentCooldownAndNoStore(t *testing.T) {
	dir := t.TempDir()
	now := observed
	clock := func() time.Time { return now }
	ctx := context.Background()
	limited := roundTripFunc(func(*http.Request) (*http.Response, error) {
		resp := lookupResponse(http.StatusTooManyRequests, "")
		resp.Header.Set("Retry-After", "7200")
		return resp, nil
	})
	var pause *CooldownError
	_, err := fetchReview(ctx, dir, mapping, lookupWindow, clock, limited)
	if !errors.As(err, &pause) || !pause.Until.Equal(observed.Add(2*time.Hour)) {
		t.Fatalf("expected provider cooldown, got %v", err)
	}
	now = now.Add(time.Hour)
	other := mapping
	other.ChannelID++
	withoutNetwork := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("provider cooldown did not apply to a different cache key")
		return nil, errors.New("unexpected network")
	})
	_, err = fetchReview(ctx, dir, other, lookupWindow, clock, withoutNetwork)
	if !errors.As(err, &pause) || !pause.Until.Equal(observed.Add(2*time.Hour)) {
		t.Fatalf("expected persisted cooldown, got %v", err)
	}
	now = now.Add(time.Hour)
	noStore := roundTripFunc(func(*http.Request) (*http.Response, error) {
		resp := lookupResponse(200, xmlResponse(200, row(1, 99000, 900, 29, 1, 2, 0, "2026-01-21 00:01:00")))
		resp.Header.Set("Cache-Control", "no-store, max-age=3600")
		return resp, nil
	})
	if _, err := fetchReview(ctx, dir, mapping, lookupWindow, clock, noStore); err != nil {
		t.Fatal(err)
	}
	if files, err := filepath.Glob(filepath.Join(dir, "*.json")); err != nil || len(files) != 0 {
		t.Fatalf("no-store response persisted: %v %v", files, err)
	}
	now = now.Add(time.Minute)
	_, err = fetchReview(ctx, dir, mapping, lookupWindow, clock, withoutNetwork)
	if !errors.As(err, &pause) || !pause.Until.Equal(observed.Add(2*time.Hour+minimumPause)) {
		t.Fatalf("expected local pause after the successful request, got %v", err)
	}
}

func TestFetchReviewRejectsUnreviewedAndUnusableLookups(t *testing.T) {
	clock := func() time.Time { return observed }
	ctx := context.Background()
	withoutNetwork := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("unreviewed or concurrent request reached transport")
		return nil, errors.New("unexpected network")
	})
	dir := t.TempDir()
	for _, w := range []LookupWindow{
		{}, {"2026-01-20", "2026-01-20"}, {"2026-01-20", "2026-02-20"}, {"2025-11-20", "2026-01-20"},
	} {
		if _, err := fetchReview(ctx, dir, mapping, w, clock, withoutNetwork); err == nil {
			t.Fatalf("accepted unsafe window: %+v", w)
		}
	}
	noChannel := mapping
	noChannel.ChannelID = 0
	if _, err := fetchReview(ctx, dir, noChannel, lookupWindow, clock, withoutNetwork); err == nil {
		t.Fatal("accepted missing channel")
	}
	if err := os.Mkdir(filepath.Join(dir, "lookup.lock"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := fetchReview(ctx, dir, mapping, lookupWindow, clock, withoutNetwork); err == nil {
		t.Fatal("accepted concurrent lookup")
	}

	rowXML := row(1, 99000, 900, 29, 1, 2, 0, "2026-01-21 00:01:00")
	for name, payload := range map[string]string{
		"body failure":   xmlResponse(404, rowXML),
		"outside window": xmlResponse(200, row(1, 99000, 900, 29, 1, 2, 0, "2026-01-24 00:00:00")),
		"oversized":      strings.Repeat("x", maxProgramBytes+1),
		"removed":        xmlResponse(200, rowXML, row(1, 99000, 900, 0, 2, 0, 1, "2026-01-21 00:01:00")),
	} {
		t.Run(name, func(t *testing.T) {
			fake := roundTripFunc(func(*http.Request) (*http.Response, error) { return lookupResponse(200, payload), nil })
			if _, err := fetchReview(ctx, t.TempDir(), mapping, lookupWindow, clock, fake); err == nil {
				t.Fatal("accepted an unusable observation")
			}
		})
	}
	calls := 0
	redirect := roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		resp := lookupResponse(http.StatusTemporaryRedirect, "")
		resp.Header.Set("Location", "https://example.test/unexpected")
		return resp, nil
	})
	if _, err := fetchReview(ctx, t.TempDir(), mapping, lookupWindow, clock, redirect); err == nil || calls != 1 {
		t.Fatalf("incautious redirect handling: calls=%d err=%v", calls, err)
	}
}

func TestLookupDurationCannotOverflow(t *testing.T) {
	const maxDuration = time.Duration(1<<63 - 1)
	now := observed
	if got := cooldown("18446744073709551615", now); !got.Equal(now.Add(maxDuration)) {
		t.Fatalf("oversized Retry-After wrapped or shortened: %s", got)
	}
	h := http.Header{"Cache-Control": {"max-age=300"}, "Age": {"18446744073709551615"}}
	if got := cacheUntil(h, now); !got.Before(now) {
		t.Fatalf("oversized Age made the response fresh: %s", got)
	}
	if got := seconds(uint64(maxDuration / time.Second)); got != maxDuration.Truncate(time.Second) {
		t.Fatalf("largest whole-second duration is invalid: %s", got)
	}
}
