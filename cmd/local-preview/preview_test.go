package main

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPreviewReleaseOnlyConfirmsFictionalLocalEpisode(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	base := previewRelease(now.Add(-time.Minute), false)
	later := previewRelease(now, true)
	if base.Validate(now) != nil || later.Validate(now) != nil || base.Provider != demoProvider || later.Provider != demoProvider {
		t.Fatal("invalid local rehearsal data")
	}
	if len(base.Titles) != 2 || len(base.Titles[0].Episodes)+len(base.Titles[1].Episodes) != 0 || len(later.Titles) != 1 {
		t.Fatal("unexpected baseline or release scope")
	}
	title := later.Titles[0]
	if title.ExternalID != "two" || !strings.HasPrefix(title.Title, "Local Preview: Sample") ||
		len(title.Relations) != 1 || title.Relations[0].Type != "PREQUEL" ||
		title.Relations[0].ExternalID != "one" || len(title.Episodes) != 1 {
		t.Fatal("confirmation escaped the fictional installment")
	}
	e := title.Episodes[0]
	if e.Number != 1 || e.Track != "SUB" || e.ScheduledAt != nil || e.ReleasedAt == nil || !e.ReleasedAt.Equal(now) {
		t.Fatalf("unexpected synthetic fact: %+v", e)
	}
}

func TestPreviewChildEnvironmentDoesNotCarryServiceConfiguration(t *testing.T) {
	keys := []string{"DATABASE_URL", "PGHOST", "PGSERVICEFILE", "MAIL_SMTP_ADDR", "RELEASE_SMTP_ADDR", "CATALOG_SYNC_IDS", "GLOBAL_ESSENTIALS_FILE", "ANALYST_OPENAI_API_KEY"}
	for _, key := range keys {
		t.Setenv(key, "must-not-use")
	}
	env := cleanEnv(t.TempDir(), "127.0.0.1:18080")
	for _, key := range keys {
		if slices.ContainsFunc(env, func(v string) bool { return strings.HasPrefix(v, key+"=") }) {
			t.Fatalf("inherited %s", key)
		}
	}
	if !slices.Contains(env, "NEXT_PUBLIC_API_BASE_URL=http://127.0.0.1:18080/api/v1") {
		t.Fatal("preview API must be on loopback")
	}
}

func TestPreviewRejectsInvalidPortsBeforeStarting(t *testing.T) {
	for _, ports := range [][2]int{{0, 3000}, {8080, 65536}, {3000, 3000}, {80, 3000}} {
		if err := run(context.Background(), strings.NewReader(""), io.Discard, "", ports[0], ports[1], false); err == nil ||
			!strings.Contains(err.Error(), "two different local preview ports") {
			t.Fatalf("ports %v returned %v", ports, err)
		}
	}
}
