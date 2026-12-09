package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestOfflineMADBHelpAndInvalidInvocation(t *testing.T) {
	var out bytes.Buffer
	now := time.Date(2026, 12, 8, 21, 40, 0, 0, time.UTC)
	if err := run([]string{"--help"}, &out, now); err != nil || !strings.Contains(out.String(), "-audit-episode-totals") {
		t.Fatalf("help: %s %v", out.String(), err)
	}
	for _, args := range [][]string{
		nil,
		{"-input=not-a-file", "-ids=C101", "-observed-at=2026-12-08T21:40:00Z"},
		{"-input=not-a-file", "-audit-episode-totals=reviewed.json", "-observed-at=2026-12-08T21:40:00Z"},
		{"-input=not-a-file", "-ids=C101", "-audit-episode-totals=reviewed.json", "-observed-at=2026-12-08T21:40:00Z"},
		{"--skip-checksum"},
	} {
		out.Reset()
		if err := run(args, &out, now); err == nil || out.Len() != 0 {
			t.Fatalf("invalid invocation: %s %v", out.String(), err)
		}
	}
}
