package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestMergeReviewReportsSafeDiagnostics(t *testing.T) {
	const private = "private synthetic value"
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"arguments", errCanonicalUUID, "valid UUIDs"},
		{"deadline", context.DeadlineExceeded, "timed out"},
		{"permission", &pgconn.PgError{Code: "42501", Message: private}, "reviewer access"},
		{"lock", &pgconn.PgError{Code: "55P03", Message: private}, "acquire a database lock"},
		{"dependency", &pgconn.PgError{Code: "P0001", Message: "retired title has dependent records", Detail: private}, "dependencies outside this review mode"},
		{"stale evidence", &pgconn.PgError{Code: "P0001", Message: "metadata or relation changed since review", Where: private}, "fresh preview"},
		{"unknown SQL", &pgconn.PgError{Code: "23505", Message: private, Detail: private}, "The catalog merge review failed."},
		{"unknown exception", &pgconn.PgError{Code: "P0001", Message: private}, "The catalog merge review failed."},
		{"unknown connection", errors.New(private), "The catalog merge review failed."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := reviewError(fmt.Errorf("review: %w", test.err))
			if !strings.Contains(got, test.want) || strings.Contains(got, private) {
				t.Fatalf("diagnostic %q, want %q without database details", got, test.want)
			}
		})
	}
}
