package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPersistentRehearsalRequiresIntactOwnedState(t *testing.T) {
	scratch, parent := t.TempDir(), t.TempDir()
	path := filepath.Join(parent, "new")
	s, err := openRehearsal(scratch, path)
	if err != nil || !s.fresh || !s.keep || !s.keys.valid() {
		t.Fatal("could not initialize opted-in fixture", err)
	}
	defer s.close()
	if _, err := openRehearsal(scratch, path); err == nil {
		t.Fatal("adopted incomplete state")
	}
	if err := os.Mkdir(filepath.Join(path, "pgdata"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.finish(); err != nil {
		t.Fatal(err)
	}
	if _, err := openRehearsal(scratch, path); err == nil {
		t.Fatal("opened active state twice")
	}
	s.close()
	reused, err := openRehearsal(scratch, path)
	if err != nil || reused.fresh || !reused.keep || reused.keys != s.keys {
		t.Fatal("failed to resume explicitly marked state", err)
	}
	reused.close()
	if err := os.WriteFile(filepath.Join(path, rehearsalReady), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openRehearsal(scratch, path); err == nil {
		t.Fatal("accepted incomplete credentials")
	}
	if _, err := os.Stat(filepath.Join(path, ".active")); !os.IsNotExist(err) {
		t.Fatal("failed open left a lock")
	}
}

func TestPersistentRehearsalNeverAdoptsOtherFiles(t *testing.T) {
	scratch, parent := t.TempDir(), t.TempDir()
	path := filepath.Join(parent, "existing")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(path, "existing-file")
	if err := os.WriteFile(sentinel, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openRehearsal(scratch, path); err == nil {
		t.Fatal("adopted existing directory")
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "keep me" {
		t.Fatal("modified unrelated data")
	}
	link := filepath.Join(parent, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := openRehearsal(scratch, link); err == nil {
		t.Fatal("followed a symlink")
	}
	if _, err := openRehearsal(scratch, "not-inside-checkout"); err == nil {
		t.Fatal("allowed rehearsal secrets inside the checkout")
	}
}
