package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPreviewCacheKeepsInstallPinnedAndExplicit(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "preview cache")
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		requested npmInstall
		mode      string
	}{
		{"default unchanged", npmInstall{}, ""},
		{"selected cache", npmInstall{cache: cache}, "--prefer-offline"},
		{"offline cache", npmInstall{cache: cache, offline: true}, "--offline"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, err := tc.requested.resolve(filepath.Join(root, "state"))
			if err != nil {
				t.Fatal(err)
			}
			args := n.args()
			if args[0] != "ci" || !slices.Contains(args, "--no-audit") || !slices.Contains(args, "--no-fund") {
				t.Fatalf("changed dependency install contract: %v", args)
			}
			if tc.mode == "" {
				if slices.Contains(args, "--cache") || slices.Contains(args, "--prefer-offline") || slices.Contains(args, "--offline") {
					t.Fatalf("default unexpectedly reused a cache: %v", args)
				}
			} else {
				c := slices.Index(args, "--cache")
				if c < 0 || !filepath.IsAbs(args[c+1]) || filepath.Base(args[c+1]) != "preview cache" ||
					!slices.Contains(args, tc.mode) {
					t.Fatalf("wrong opt-in behavior: %v", args)
				}
			}
		})
	}
}

func TestPreviewCacheRejectsCheckoutSymlinksAndRehearsalDirectories(t *testing.T) {
	root, repo := t.TempDir(), t.TempDir()
	t.Chdir(repo)
	folder := func(path string, mode os.FileMode) {
		t.Helper()
		if err := os.Mkdir(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	cache, public := filepath.Join(root, "cache"), filepath.Join(root, "public")
	rehearsal := filepath.Join(root, "rehearsal")
	child := filepath.Join(rehearsal, "nested")
	workdir := filepath.Join(repo, "cache")
	folder(cache, 0700)
	folder(public, 0755)
	if err := os.Chmod(public, 0755); err != nil {
		t.Fatal(err)
	}
	folder(rehearsal, 0700)
	folder(child, 0700)
	folder(workdir, 0700)
	shared := filepath.Join(root, "shared")
	folder(shared, 0700)
	if err := os.Chmod(shared, 0777); err != nil {
		t.Fatal(err)
	}
	sharedCache := filepath.Join(shared, "cache")
	folder(sharedCache, 0700)
	if err := os.WriteFile(filepath.Join(rehearsal, rehearsalReady), []byte("not read as a cache"), 0600); err != nil {
		t.Fatal(err)
	}
	symlink, symlinkParent := filepath.Join(root, "link"), filepath.Join(root, "another")
	if err := os.Symlink(cache, symlink); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(rehearsal, symlinkParent); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ cache, state string }{
		{public, ""}, {sharedCache, ""}, {symlink, ""}, {filepath.Join(root, "missing"), ""}, {workdir, ""},
		{cache, cache}, {cache, filepath.Join(cache, "future-state")}, {child, rehearsal},
		{rehearsal, ""}, {child, ""}, {filepath.Join(symlinkParent, "nested"), rehearsal},
	} {
		if _, err := (npmInstall{cache: tc.cache}).resolve(tc.state); !errors.Is(err, errPreviewCache) {
			t.Fatalf("accepted unsafe cache %q and state %q: %v", tc.cache, tc.state, err)
		}
	}
	if _, err := (npmInstall{offline: true}).resolve(""); err == nil || !strings.Contains(err.Error(), "requires -npm-cache") {
		t.Fatalf("accepted offline without a cache: %v", err)
	}
}

func TestPreviewOfflineCacheMissDoesNotCreateRetainedState(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	tools, base := t.TempDir(), t.TempDir()
	t.Setenv("PATH", tools)
	log := filepath.Join(base, "args")
	for _, tool := range []string{"node", "postgres", "initdb"} {
		if err := os.WriteFile(filepath.Join(tools, tool), []byte("#!/bin/sh\nexit 52\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	npm := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + log + "\"\nexit 88\n"
	if err := os.WriteFile(filepath.Join(tools, "npm"), []byte(npm), 0700); err != nil {
		t.Fatal(err)
	}
	cache, state := filepath.Join(base, "cache"), filepath.Join(base, "retained")
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	api, dashboard := unusedPreviewPorts(t)
	if err := run(context.Background(), nil, io.Discard, state, api, dashboard, noPreviewUpgrade, npmInstall{cache: cache, offline: true}); err == nil ||
		!strings.Contains(err.Error(), "retry without -npm-offline") {
		t.Fatalf("unexpected cache miss: %v", err)
	}
	args, err := os.ReadFile(log)
	if err != nil || !strings.Contains(string(args), "\n--offline\n") || !strings.Contains(string(args), "\n--cache\n") {
		t.Fatalf("npm did not receive offline cache flags: %v", err)
	}
	if _, err := os.Lstat(state); !os.IsNotExist(err) {
		t.Fatal("a cache miss touched the retained rehearsal")
	}
}
