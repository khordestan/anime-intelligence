package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

type fakePurger struct {
	results []postgres.CredentialCleanup
	err     error
	calls   int
}

func (f *fakePurger) PurgeExpiredCredentials(context.Context) (postgres.CredentialCleanup, error) {
	f.calls++
	if f.calls > len(f.results) {
		return postgres.CredentialCleanup{}, f.err
	}
	return f.results[f.calls-1], nil
}

func TestCredentialCleanupPassDrainsFullBatches(t *testing.T) {
	full := postgres.CredentialCleanupBatch
	purger := &fakePurger{results: []postgres.CredentialCleanup{{Sessions: int64(full), Challenges: 3}, {Sessions: 7}}}
	var logs bytes.Buffer
	credentialCleanupPass(context.Background(), purger, slog.New(slog.NewTextHandler(&logs, nil)))
	if purger.calls != 2 {
		t.Fatal("pass stopped early or continued after a partial batch", purger.calls)
	}
	if !strings.Contains(logs.String(), "sessions=507") || !strings.Contains(logs.String(), "proofs=3") {
		t.Fatal("pass did not report removed totals", logs.String())
	}
}

func TestCredentialCleanupPassIsBoundedAndLogsFixedErrors(t *testing.T) {
	full := postgres.CredentialCleanup{Sessions: int64(postgres.CredentialCleanupBatch)}
	results := make([]postgres.CredentialCleanup, 50)
	for i := range results {
		results[i] = full
	}
	purger := &fakePurger{results: results}
	credentialCleanupPass(context.Background(), purger, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if purger.calls != 20 {
		t.Fatal("pass is not bounded", purger.calls)
	}

	var logs bytes.Buffer
	failing := &fakePurger{err: errors.New("postgres://user:secret@db/private detail")}
	credentialCleanupPass(context.Background(), failing, slog.New(slog.NewTextHandler(&logs, nil)))
	if failing.calls != 1 || !strings.Contains(logs.String(), "expired credential cleanup failed") || strings.Contains(logs.String(), "secret") {
		t.Fatal("cleanup error was retried in-pass or disclosed details", failing.calls, logs.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	idle := &fakePurger{}
	credentialCleanupPass(ctx, idle, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if idle.calls != 0 {
		t.Fatal("cancelled pass touched the database", idle.calls)
	}
}
