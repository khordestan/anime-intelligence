package main

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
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
	keys := []string{"DATABASE_URL", "PGHOST", "PGSERVICEFILE", "MAIL_SMTP_ADDR", "RELEASE_SMTP_ADDR", "CATALOG_SYNC_IDS", "GLOBAL_ESSENTIALS_FILE", "ANALYST_OPENAI_API_KEY", "NEXT_PUBLIC_ANIME_PREVIEW_DATA"}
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

func TestPreviewDashboardEnvOnlyMarksPreviewBuilds(t *testing.T) {
	base := cleanEnv(t.TempDir(), "127.0.0.1:18080")
	for retained, mode := range map[bool]string{false: "disposable", true: "retained"} {
		want := append(slices.Clone(base), "NEXT_PUBLIC_ANIME_PREVIEW_DATA="+mode)
		if got := previewDashboardEnv(base, retained); !slices.Equal(got, want) {
			t.Fatalf("unexpected isolated build environment for %s", mode)
		}
	}
	if slices.ContainsFunc(base, func(v string) bool { return strings.HasPrefix(v, "NEXT_PUBLIC_ANIME_PREVIEW_DATA=") }) {
		t.Fatal("preview-only marker escaped the dashboard build")
	}
}

func TestPreviewRejectsInvalidPortsBeforeStarting(t *testing.T) {
	for _, ports := range [][2]int{{0, 3000}, {8080, 65536}, {3000, 3000}, {80, 3000}} {
		if err := run(context.Background(), strings.NewReader(""), io.Discard, "", ports[0], ports[1], noPreviewUpgrade, npmInstall{}); err == nil ||
			!strings.Contains(err.Error(), "two different local preview ports") {
			t.Fatalf("ports %v returned %v", ports, err)
		}
	}
}

func TestLocalPreviewCanRetrySameRehearsalPathAfterDashboardPreparationFails(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	tools := t.TempDir()
	// Deliberately fail dependency installation after successful version probes.
	stubPreviewVersions(t, tools, "v22.15.0")
	stubPreviewTool(t, tools, "npm", "exit 42")
	t.Setenv("PATH", tools)
	apiPort, dashboardPort := unusedPreviewPorts(t)
	statePath := filepath.Join(t.TempDir(), "preview")
	for attempt := range 2 {
		err := run(context.Background(), strings.NewReader(""), io.Discard, statePath, apiPort, dashboardPort, noPreviewUpgrade, npmInstall{})
		if err == nil || !strings.Contains(err.Error(), "could not install the pinned dashboard dependencies") {
			t.Fatalf("attempt %d did not reach dashboard preparation: %v", attempt+1, err)
		}
		if _, err := os.Lstat(statePath); !os.IsNotExist(err) {
			t.Fatalf("failed dashboard preparation left the retained path behind: %v", err)
		}
	}
}

func unusedPreviewPorts(t *testing.T) (int, int) {
	t.Helper()
	var reservations []*net.TCPListener
	for range 2 {
		listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		reservations = append(reservations, listener)
	}
	apiPort, dashboardPort := reservations[0].Addr().(*net.TCPAddr).Port, reservations[1].Addr().(*net.TCPAddr).Port
	for _, listener := range reservations {
		if err := listener.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return apiPort, dashboardPort
}
