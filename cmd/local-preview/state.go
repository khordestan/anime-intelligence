package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const rehearsalReady = ".anime-intelligence-rehearsal-v1"
const rehearsalAccounts = "synthetic-accounts.txt"

var errState = errors.New("rehearsal state must be a new directory or a private, intact local-preview rehearsal; existing files were left untouched")

type rehearsalKeys struct {
	Admin, Runtime, Curator, First, Second string
}

type rehearsalState struct {
	root        string
	fresh, keep bool
	keys        rehearsalKeys
	unlock      func()
}

func openRehearsal(scratch, requested string) (rehearsalState, error) {
	return openRehearsalState(scratch, requested, false)
}

func openRehearsalState(scratch, requested string, existingOnly bool) (rehearsalState, error) {
	s := rehearsalState{root: scratch, fresh: true, keys: rehearsalKeys{
		Admin: randomToken(), Runtime: randomToken(), Curator: randomToken(), First: randomToken(), Second: randomToken(),
	}}
	if requested == "" {
		return s, nil
	}
	path, err := filepath.Abs(requested)
	if err != nil {
		return rehearsalState{}, errState
	}
	// The nearest existing parent is resolved before use, and the state
	// directory itself is never followed if it is a symbolic link.
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return rehearsalState{}, errState
	}
	parentInfo, err := os.Stat(parent)
	if err != nil || parentInfo.Mode().Perm()&0022 != 0 {
		return rehearsalState{}, errState
	}
	s.root = filepath.Join(parent, filepath.Base(path))
	cwd, err := os.Getwd()
	if err != nil {
		return rehearsalState{}, errState
	}
	repo, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return rehearsalState{}, errState
	}
	relative, err := filepath.Rel(repo, s.root)
	if err != nil || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
		return rehearsalState{}, errors.New("select a rehearsal state directory outside the source checkout")
	}
	s.keep = true
	if !existingOnly {
		err = os.Mkdir(s.root, 0700)
		s.fresh = err == nil
		if !s.fresh && !os.IsExist(err) {
			return rehearsalState{}, errState
		}
	} else {
		s.fresh = false
		if !privatePath(s.root, true) {
			return rehearsalState{}, errors.New("select an existing private local rehearsal for this catalog update")
		}
	}
	if !privatePath(s.root, true) {
		return rehearsalState{}, errState
	}
	marker := filepath.Join(s.root, rehearsalReady)
	data := filepath.Join(s.root, "pgdata")
	accounts := filepath.Join(s.root, rehearsalAccounts)
	if !s.fresh && (!privatePath(marker, false) || !privatePath(data, true) || !privatePath(accounts, false)) {
		return rehearsalState{}, errState
	}
	lock := filepath.Join(s.root, ".active")
	if err := os.Mkdir(lock, 0700); err != nil {
		return rehearsalState{}, errors.New("local rehearsal state is locked; another run may be active")
	}
	s.unlock = func() { _ = os.Remove(lock) }
	if s.fresh {
		return s, nil
	}
	file, err := os.Open(marker)
	if err != nil {
		s.close()
		return rehearsalState{}, errState
	}
	defer file.Close()
	buf, err := io.ReadAll(io.LimitReader(file, 1024))
	s.keys = rehearsalKeys{}
	if err != nil || len(buf) == 1024 || json.Unmarshal(buf, &s.keys) != nil || !s.keys.valid() {
		s.close()
		return rehearsalState{}, errState
	}
	return s, nil
}

func (k rehearsalKeys) valid() bool {
	seen := map[string]bool{}
	for _, token := range []string{k.Admin, k.Runtime, k.Curator, k.First, k.Second} {
		decoded, err := hex.DecodeString(token)
		if err != nil || len(decoded) != 24 || seen[token] {
			return false
		}
		seen[token] = true
	}
	return true
}

func privatePath(path string, directory bool) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if directory {
		return info.IsDir() && info.Mode().Perm() == 0700
	}
	return info.Mode().IsRegular() && info.Mode().Perm() == 0600
}

func writeNewPrivate(path, contents string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.WriteString(contents); err != nil {
		return err
	}
	return f.Sync()
}

func (s rehearsalState) finish() error {
	// Mark ready only after the database, maps and both synthetic accounts
	// exist. An interrupted first run is never reused as if it were complete.
	logins := fmt.Sprintf("%s %s\n%s %s\n", previewEmail, s.keys.First, secondEmail, s.keys.Second)
	if err := writeNewPrivate(filepath.Join(s.root, rehearsalAccounts), logins); err != nil {
		return errors.New("could not write private synthetic sign-in details")
	}
	buf, err := json.Marshal(s.keys)
	if err != nil || writeNewPrivate(filepath.Join(s.root, rehearsalReady), string(buf)) != nil {
		return errors.New("could not mark the synthetic rehearsal state ready")
	}
	return nil
}

func (s *rehearsalState) close() {
	if s.unlock != nil {
		s.unlock()
		s.unlock = nil
	}
}
