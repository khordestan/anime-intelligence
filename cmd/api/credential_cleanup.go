package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
)

const credentialCleanupInterval = 10 * time.Minute

type credentialPurger interface {
	PurgeExpiredCredentials(context.Context) (postgres.CredentialCleanup, error)
}

// runCredentialCleanup removes dead sessions and proofs at startup and then
// every ten minutes. A full batch continues immediately, up to a fixed number
// of batches per pass, so a backlog drains without monopolizing the database.
// Errors are logged with a fixed message and retried on the next pass.
func runCredentialCleanup(ctx context.Context, db credentialPurger, logger *slog.Logger, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		credentialCleanupPass(ctx, db, logger)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func credentialCleanupPass(ctx context.Context, db credentialPurger, logger *slog.Logger) {
	const maxBatches = 20
	var sessions, challenges int64
	for range maxBatches {
		if ctx.Err() != nil {
			break
		}
		batchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		result, err := db.PurgeExpiredCredentials(batchCtx)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				logger.Error("expired credential cleanup failed")
			}
			break
		}
		sessions += result.Sessions
		challenges += result.Challenges
		if result.Sessions < postgres.CredentialCleanupBatch && result.Challenges < postgres.CredentialCleanupBatch {
			break
		}
	}
	if sessions > 0 || challenges > 0 {
		logger.Info("expired credentials removed", "sessions", sessions, "proofs", challenges)
	}
}
