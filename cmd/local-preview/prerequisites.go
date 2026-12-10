package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

var (
	pg17Init  = regexp.MustCompile(`^initdb \(PostgreSQL\) 17([. \r\n]|$)`)
	nodeMajor = regexp.MustCompile(`^v([0-9]+)\.[0-9]+\.[0-9]+[\r\n]*$`)
)

func checkPreviewPrerequisites(ctx context.Context) error {
	if _, err := os.Stat("deployments/runtime-role.sql"); err != nil {
		return errors.New("run local-preview from the repository root")
	}
	// Version probes don't need any application, database, or npm settings.
	env := []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C"}
	for _, key := range []string{"LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH"} {
		if value := os.Getenv(key); value != "" {
			env = append(env, key+"="+value)
		}
	}
	return checkPreviewTools(ctx, env)
}

func checkPreviewTools(ctx context.Context, env []string) error {
	var problems []error
	for _, tool := range []struct {
		name, required string
		valid          func([]byte) bool
	}{
		{"postgres", "PostgreSQL 17 postgres", pg17.Match},
		{"initdb", "PostgreSQL 17 initdb", pg17Init.Match},
		{"node", "Node.js 22 or newer", node22OrNewer},
		{"npm", "", nil},
	} {
		path, err := executable(tool.name)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		if tool.valid == nil {
			continue
		}
		probe, cancel := context.WithTimeout(ctx, 3*time.Second)
		cmd := exec.CommandContext(probe, path, "--version")
		cmd.Env = env
		cmd.WaitDelay = time.Second
		output, err := cmd.Output()
		cancel()
		if err != nil || !tool.valid(output) {
			problems = append(problems, fmt.Errorf("local preview requires %s on PATH", tool.required))
		}
	}
	return errors.Join(problems...)
}

func node22OrNewer(output []byte) bool {
	match := nodeMajor.FindSubmatch(output)
	if len(match) != 2 {
		return false
	}
	major, err := strconv.Atoi(string(match[1]))
	return err == nil && major >= 22
}
