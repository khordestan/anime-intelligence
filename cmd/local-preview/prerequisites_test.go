package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stubPreviewTool(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func stubPreviewVersions(t *testing.T, dir, node string) {
	t.Helper()
	for name, version := range map[string]string{
		"postgres": "postgres (PostgreSQL) 17.12", "initdb": "initdb (PostgreSQL) 17.12", "node": node,
	} {
		stubPreviewTool(t, dir, name, `[ "$#" -eq 1 ] && [ "$1" = --version ] && [ -z "${DATABASE_URL+x}" ] || exit 29
printf '%s\n' '`+version+`'`)
	}
}

func TestPreviewPreflightChecksVersionsWithoutInstalling(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("DATABASE_URL", "synthetic-should-not-be-passed")
	marker := filepath.Join(dir, "npm.executed")
	env := []string{"PATH=" + dir, "LC_ALL=C"}
	stubPreviewVersions(t, dir, "v20.19.0")
	stubPreviewTool(t, dir, "initdb", "echo 'initdb (PostgreSQL) 16.9'")
	if err := checkPreviewTools(context.Background(), env); err == nil ||
		!strings.Contains(err.Error(), "PostgreSQL 17 initdb") ||
		!strings.Contains(err.Error(), "Node.js 22 or newer") ||
		!strings.Contains(err.Error(), "npm on PATH") ||
		strings.Contains(err.Error(), "17 postgres") {
		t.Fatalf("incorrect preflight result: %v", err)
	}
	stubPreviewVersions(t, dir, "v22.15.0")
	stubPreviewTool(t, dir, "postgres", "echo 'postgres (PostgreSQL) 17.12 (Homebrew)'")
	stubPreviewTool(t, dir, "npm", "echo invoked > \"$0.executed\"\nexit 29")
	if err := checkPreviewTools(context.Background(), env); err != nil {
		t.Fatalf("supported tools rejected: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("preflight executed npm: %v", err)
	}
}

func TestPreviewPreflightStopsNormalStartBeforeInstallOrStateChanges(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	stubPreviewVersions(t, dir, "v22.15.0")
	stubPreviewTool(t, dir, "postgres", "echo 'postgres (PostgreSQL) 16.9'")
	stubPreviewTool(t, dir, "npm", "echo invoked > \"$0.executed\"\nexit 29")
	state := filepath.Join(dir, "retained")
	api, dashboard := unusedPreviewPorts(t)
	if err := run(context.Background(), nil, io.Discard, state, api, dashboard, noPreviewUpgrade, npmInstall{}); err == nil ||
		!strings.Contains(err.Error(), "PostgreSQL 17 postgres") {
		t.Fatalf("normal preview didn't diagnose the tool mismatch first: %v", err)
	}
	for _, path := range []string{state, filepath.Join(dir, "npm.executed")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("tool mismatch did not leave %s absent: %v", path, err)
		}
	}
}
