package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type npmInstall struct {
	cache   string
	offline bool
}

var errPreviewCache = errors.New("select an existing private (0700), non-symlink npm cache directory outside the checkout and rehearsal state")

func (n npmInstall) resolve(state string) (npmInstall, error) {
	if n.cache == "" {
		if n.offline {
			return npmInstall{}, errors.New("-npm-offline requires -npm-cache")
		}
		return n, nil
	}
	cache, err := canonicalLeaf(n.cache)
	if err != nil || !privatePath(cache, true) {
		return npmInstall{}, errPreviewCache
	}
	parent, err := os.Stat(filepath.Dir(cache))
	if err != nil || parent.Mode().Perm()&0022 != 0 {
		return npmInstall{}, errPreviewCache
	}
	current, err := os.Getwd()
	if err != nil {
		return npmInstall{}, errPreviewCache
	}
	repo, err := filepath.EvalSymlinks(current)
	if err != nil || pathsOverlap(cache, repo) {
		return npmInstall{}, errPreviewCache
	}
	if state != "" {
		rehearsal, err := canonicalLeaf(state)
		if err != nil || pathsOverlap(cache, rehearsal) {
			return npmInstall{}, errPreviewCache
		}
	}
	// A prior rehearsal is not a cache, even when it wasn't selected for
	// this run. Check names only, never read its metadata or data files.
	for dir := cache; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, rehearsalReady)); !os.IsNotExist(err) {
			return npmInstall{}, errPreviewCache
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	n.cache = cache
	return n, nil
}

// Resolve the parent but not the final component; callers can reject a leaf
// symlink with Lstat instead of quietly adopting its target.
func canonicalLeaf(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(abs)), nil
}

func pathsOverlap(a, b string) bool {
	within := func(parent, path string) bool {
		rel, err := filepath.Rel(parent, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return within(a, b) || within(b, a)
}

func (n npmInstall) args() []string {
	args := []string{"ci", "--no-audit", "--no-fund", "--fetch-retries=1", "--fetch-timeout=30000"}
	if n.cache == "" {
		return args
	}
	args = append(args, "--cache", n.cache)
	if n.offline {
		return append(args, "--offline")
	}
	return append(args, "--prefer-offline")
}
