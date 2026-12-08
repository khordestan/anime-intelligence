package shoboi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/khordestan/anime-intelligence/internal/modules/catalog/feed"
)

const (
	programEndpoint = "https://cal.syoboi.jp/db.php"
	programAgent    = "AnimeIntelligence/1.0 (+https://github.com/khordestan/anime-intelligence)"
	queryDate       = "20060102_150405"
	minimumPause    = 5 * time.Minute
	maxCacheBytes   = 1 << 20
)

var ErrLookup = errors.New("Shoboi schedule lookup failed")

// LookupWindow selects inclusive start and exclusive end Japanese dates.
type LookupWindow struct{ From, Until string }

type LookupResult struct {
	Snapshot feed.Snapshot
	Cached   bool
}

type CooldownError struct{ Until time.Time }

func (e *CooldownError) Error() string {
	return "Shoboi lookup paused until " + e.Until.UTC().Format(time.RFC3339)
}

type lookupCache struct {
	ValidUntil time.Time     `json:"validUntil"`
	Snapshot   feed.Snapshot `json:"snapshot"`
}

// FetchReview prepares a schedule snapshot for one manually reviewed scope.
// This has no database access or worker integration. Operators must use a
// single shared, local cache directory per machine and avoid scheduled calls.
func FetchReview(ctx context.Context, cacheDir string, review Review, window LookupWindow) (LookupResult, error) {
	return fetchReview(ctx, cacheDir, review, window, time.Now, nil)
}

func buildLookup(review Review, window LookupWindow, now time.Time) (string, error) {
	from, e1 := time.ParseInLocation(time.DateOnly, window.From, japan)
	until, e2 := time.ParseInLocation(time.DateOnly, window.Until, japan)
	if !positive(review.TitleID) || !positive(review.ChannelID) || review.Season < 1 || review.Part < 0 ||
		review.First < 1 || review.Last < review.First || review.Last > 100000 || review.Last-review.First >= 100 ||
		strings.TrimSpace(review.Title) == "" || len(review.Title) > 400 ||
		e1 != nil || e2 != nil || from.Year() < 1990 || !from.Before(until) ||
		until.Sub(from) > 31*24*time.Hour || until.After(now.Add(7*24*time.Hour)) {
		return "", feed.ErrInvalid
	}
	query := url.Values{
		"Command": {"ProgLookup"}, "TID": {strconv.Itoa(review.TitleID)}, "ChID": {strconv.Itoa(review.ChannelID)},
		"StTime": {from.Format(queryDate) + "-" + until.Format(queryDate)},
		"Fields": {"PID,TID,ChID,Count,Revision,Flag,Deleted,StTime,EdTime"},
	}
	// Filtering by Count would omit revised rows without a regular episode
	// number. Keep those rows so Convert can discard superseded predictions.
	return programEndpoint + "?" + query.Encode(), nil
}

func fetchReview(ctx context.Context, dir string, review Review, window LookupWindow, clock func() time.Time, transport http.RoundTripper) (LookupResult, error) {
	empty := LookupResult{}
	now := clock().UTC()
	endpoint, err := buildLookup(review, window, now)
	if err != nil {
		return empty, err
	}
	if dir == "" || os.MkdirAll(dir, 0700) != nil {
		return empty, ErrLookup
	}
	lock := filepath.Join(dir, "lookup.lock")
	if err := os.Mkdir(lock, 0700); err != nil {
		return empty, ErrLookup
	}
	defer os.Remove(lock)

	lookupKey, err := json.Marshal(struct {
		URL    string
		Review Review
	}{endpoint, review})
	if err != nil {
		return empty, ErrLookup
	}
	hash := sha256.Sum256(lookupKey)
	cache := filepath.Join(dir, hex.EncodeToString(hash[:])+".json")
	saved, err := readLookupFile(cache, maxCacheBytes)
	if err != nil {
		return empty, ErrLookup
	}
	if saved != nil {
		var cached lookupCache
		if json.Unmarshal(saved, &cached) != nil {
			return empty, ErrLookup
		}
		if now.Before(cached.ValidUntil) && lookupMatches(cached.Snapshot, review, window, now) {
			return LookupResult{Snapshot: cached.Snapshot, Cached: true}, nil
		}
	}
	pacing := filepath.Join(dir, "not-before")
	stamp, err := readLookupFile(pacing, 80)
	if err != nil {
		return empty, ErrLookup
	}
	if stamp != nil {
		after, err := time.Parse(time.RFC3339Nano, string(stamp))
		if err != nil {
			return empty, ErrLookup
		}
		if now.Before(after) {
			return empty, &CooldownError{after}
		}
	}

	client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return empty, ErrLookup
	}
	if err := writeLookupFile(pacing, []byte(now.Add(minimumPause).Format(time.RFC3339Nano))); err != nil {
		return empty, ErrLookup
	}
	req.Header.Set("User-Agent", programAgent)
	req.Header.Set("Accept", "application/xml, text/xml")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return empty, ErrLookup
	}
	defer resp.Body.Close()
	received := clock().UTC()
	until := cooldown(resp.Header.Get("Retry-After"), received)
	if err := writeLookupFile(pacing, []byte(until.Format(time.RFC3339Nano))); err != nil {
		return empty, ErrLookup
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
		return empty, &CooldownError{until}
	}
	typ, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || err != nil || (typ != "application/xml" && typ != "text/xml") {
		return empty, ErrLookup
	}
	validatedAt := clock()
	out, err := Convert(resp.Body, review, received, validatedAt)
	if err != nil || !lookupMatches(out, review, window, validatedAt) {
		return empty, feed.ErrInvalid
	}
	fresh := cacheUntil(resp.Header, received)
	if fresh.After(received) {
		v, err := json.Marshal(lookupCache{fresh, out})
		if err != nil || len(v) > maxCacheBytes || writeLookupFile(cache, v) != nil {
			return empty, ErrLookup
		}
	}
	return LookupResult{Snapshot: out}, nil
}

func lookupMatches(out feed.Snapshot, review Review, window LookupWindow, now time.Time) bool {
	if out.Provider != Provider || len(out.Titles) != 1 || out.Validate(now) != nil || !ScheduleOnly(out) {
		return false
	}
	t := out.Titles[0]
	if t.ExternalID != strconv.Itoa(review.TitleID) || t.Title != strings.TrimSpace(review.Title) ||
		t.SeasonNumber != review.Season || t.PartNumber != review.Part {
		return false
	}
	for _, e := range t.Episodes {
		localDay := e.ScheduledAt.In(japan).Format(time.DateOnly)
		if localDay < window.From || localDay >= window.Until || e.Number > review.Last-review.First+1 {
			return false
		}
	}
	return true
}

func cooldown(value string, now time.Time) time.Time {
	until := now.Add(minimumPause)
	if sec, err := strconv.ParseUint(value, 10, 64); err == nil {
		next := now.Add(seconds(sec))
		if next.After(until) {
			until = next
		}
	} else if t, err := http.ParseTime(value); err == nil && t.After(until) {
		until = t
	}
	return until
}

func seconds(n uint64) time.Duration {
	const maxDuration = time.Duration(1<<63 - 1)
	if n > uint64(maxDuration/time.Second) {
		return maxDuration
	}
	return time.Duration(n) * time.Second
}

func cacheUntil(header http.Header, now time.Time) time.Time {
	var maxAge *uint64
	for _, key := range strings.Split(strings.Join(header.Values("Vary"), ","), ",") {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "", "accept", "accept-encoding", "user-agent":
		default:
			return time.Time{}
		}
	}
	if strings.EqualFold(strings.TrimSpace(header.Get("Pragma")), "no-cache") {
		return time.Time{}
	}
	for _, directive := range strings.Split(strings.Join(header.Values("Cache-Control"), ","), ",") {
		key, value, _ := strings.Cut(strings.ToLower(strings.TrimSpace(directive)), "=")
		switch key {
		case "private", "no-store", "no-cache":
			return time.Time{}
		case "max-age":
			v, err := strconv.ParseUint(strings.Trim(value, "\""), 10, 64)
			if err != nil || maxAge != nil {
				return time.Time{}
			}
			maxAge = &v
		}
	}
	age := time.Duration(0)
	if raw := header.Get("Age"); raw != "" {
		value, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return time.Time{}
		}
		age = seconds(value)
	}
	if date, err := http.ParseTime(header.Get("Date")); err == nil {
		age = max(age, now.Sub(date))
	}
	if maxAge != nil {
		return now.Add(seconds(*maxAge) - age)
	}
	if raw := header.Get("Expires"); raw != "" {
		expires, _ := http.ParseTime(raw)
		return expires
	}
	return now.Add(30*time.Minute - age)
}

func readLookupFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit || len(bytes.TrimSpace(data)) == 0 {
		return nil, ErrLookup
	}
	return data, nil
}

func writeLookupFile(path string, data []byte) error {
	dir, name := filepath.Split(path)
	f, err := os.CreateTemp(dir, "."+name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
