package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/migrations"
)

func executable(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("local preview requires %s on PATH", name)
	}
	return path, nil
}

func cleanEnv(dir, apiAddr string) []string {
	env := []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + dir, "LC_ALL=C", "NEXT_TELEMETRY_DISABLED=1",
		"NEXT_PUBLIC_API_BASE_URL=http://" + apiAddr + "/api/v1", "npm_config_cache=" + filepath.Join(dir, "npm-cache")}
	// Bundled local PostgreSQL builds can depend on their adjacent dynamic
	// libraries. Do not copy application or database connection variables.
	for _, key := range []string{"LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH"} {
		if value := os.Getenv(key); value != "" {
			env = append(env, key+"="+value)
		}
	}
	return env
}

// This display-only marker belongs only to a dashboard built by the preview
// command, not the stock browser/API rehearsal or any runtime capability.
func previewDashboardEnv(env []string, retained bool) []string {
	mode := "disposable"
	if retained {
		mode = "retained"
	}
	return append(slices.Clone(env), "NEXT_PUBLIC_ANIME_PREVIEW_DATA="+mode)
}

func prepareDashboard(ctx context.Context, dir string, env []string, options npmInstall) (string, error) {
	web := filepath.Join(dir, "web")
	if err := os.Mkdir(web, 0700); err != nil {
		return "", err
	}
	// Copy only build inputs, never the source checkout's .env, .next,
	// node_modules, browser state, optional manifest, or private files.
	paths := []string{"app", "lib", "public", "package.json", "package-lock.json", "tsconfig.json", "next.config.ts", "postcss.config.mjs", "AGENTS.md"}
	for _, name := range paths {
		src := filepath.Join("web", name)
		if err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return errors.New("dashboard build inputs must not contain symlinks")
			}
			relative, err := filepath.Rel("web", path)
			if err != nil {
				return err
			}
			out := filepath.Join(web, relative)
			if d.IsDir() {
				return os.MkdirAll(out, 0700)
			}
			if !d.Type().IsRegular() {
				return errors.New("unexpected dashboard build input")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(out, data, 0600)
		}); err != nil {
			return "", errors.New("could not stage the dashboard build inputs")
		}
	}
	installCtx, cancelInstall := context.WithTimeout(ctx, 3*time.Minute)
	defer cancelInstall()
	install := exec.CommandContext(installCtx, "npm", options.args()...)
	install.Dir, install.Env = web, slices.Clone(env)
	// Allow an ordinary package proxy or organization CA for npm only. The
	// runtime, database and frontend build still receive the clean environment.
	for _, key := range []string{"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy", "NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE"} {
		if value := os.Getenv(key); value != "" {
			install.Env = append(install.Env, key+"="+value)
		}
	}
	install.Stdout, install.Stderr = os.Stdout, os.Stderr
	if err := install.Run(); err != nil {
		if options.offline {
			return "", errors.New("could not install from the npm cache; retry without -npm-offline to fill it")
		}
		return "", errors.New("could not install the pinned dashboard dependencies")
	}

	buildCtx, cancelBuild := context.WithTimeout(ctx, 3*time.Minute)
	defer cancelBuild()
	build := exec.CommandContext(buildCtx, "node", filepath.Join("node_modules", "next", "dist", "bin", "next"), "build")
	build.Dir, build.Env = web, env
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return "", errors.New("could not build the local dashboard")
	}
	return web, nil
}

func startChild(dir string, env []string, name string, args ...string) (<-chan error, func(), error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	done := make(chan error, 1)
	stopped := make(chan struct{})
	go func() { done <- cmd.Wait(); close(stopped) }()
	return done, func() {
		_ = cmd.Process.Signal(os.Interrupt)
		select {
		case <-stopped:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
			<-stopped
		}
	}, nil
}

func waitHTTP(ctx context.Context, endpoint string, done <-chan error) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-done:
			return errors.New("local dashboard exited before becoming ready")
		case <-ctx.Done():
			return errors.New("local dashboard did not become ready")
		case <-tick.C:
		}
	}
}

var pg17 = regexp.MustCompile(`^postgres \(PostgreSQL\) 17([. \r\n]|$)`)

func startDatabase(ctx context.Context, dir string, env []string, state rehearsalState) (*pgx.Conn, *pgx.Conn, *postgres.DB, func(), error) {
	bad := func(msg string) (*pgx.Conn, *pgx.Conn, *postgres.DB, func(), error) {
		return nil, nil, nil, nil, errors.New(msg)
	}
	version := exec.CommandContext(ctx, "postgres", "--version")
	version.Env = env
	if reported, err := version.Output(); err != nil || !pg17.Match(reported) {
		return bad("local preview requires PostgreSQL 17 on PATH")
	}
	data := filepath.Join(state.root, "pgdata")
	if state.fresh {
		pwFile := filepath.Join(dir, "pg-password")
		if err := os.WriteFile(pwFile, []byte(state.keys.Admin+"\n"), 0600); err != nil {
			return bad("could not provision local database credentials")
		}
		defer os.Remove(pwFile)
		init := exec.CommandContext(ctx, "initdb", "-D", data, "-U", "preview_admin", "--auth=scram-sha-256", "--pwfile="+pwFile, "--no-locale", "-E", "UTF8")
		init.Env = env
		if err := init.Run(); err != nil {
			return bad("could not initialize local PostgreSQL; run as a non-root user")
		}
	}
	address, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return bad("could not allocate a disposable database port")
	}
	host := address.Addr().String()
	port := fmt.Sprint(address.Addr().(*net.TCPAddr).Port)
	_ = address.Close()
	done, stop, err := startChild(dir, env, "postgres", "-D", data, "-h", "127.0.0.1", "-p", port, "-c", "unix_socket_directories=")
	if err != nil {
		return bad("could not start disposable PostgreSQL")
	}
	ok := false
	defer func() {
		if !ok {
			stop()
		}
	}()
	dsn := func(role, password string) string {
		// All credentials are random hex; no database URL is read from the environment.
		return (&url.URL{Scheme: "postgres", Host: host, Path: "/postgres", User: url.UserPassword(role, password), RawQuery: "sslmode=disable&connect_timeout=2"}).String()
	}
	pgctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var admin *pgx.Conn
	for admin == nil {
		conn, err := pgx.Connect(pgctx, dsn("preview_admin", state.keys.Admin))
		if err == nil {
			admin = conn
			break
		}
		select {
		case <-done:
			return bad("disposable PostgreSQL exited before becoming ready")
		case <-pgctx.Done():
			return bad("disposable PostgreSQL did not become ready")
		case <-time.After(120 * time.Millisecond):
		}
	}
	defer func() {
		if !ok {
			_ = admin.Close(context.Background())
		}
	}()
	if err := migrations.Apply(ctx, admin); err != nil {
		return bad("could not migrate disposable PostgreSQL")
	}
	for _, filename := range []string{"runtime-role.sql", "curator-role.sql"} {
		grants, err := os.ReadFile(filepath.Join("deployments", filename))
		if err != nil {
			return bad("could not read preview role provisioning")
		}
		if _, err = admin.Exec(ctx, string(grants)); err != nil {
			return bad("could not provision the restricted preview roles")
		}
	}
	if state.fresh {
		if _, err = admin.Exec(ctx, "ALTER ROLE anime_runtime PASSWORD '"+state.keys.Runtime+"'"); err != nil {
			return bad("could not set the local runtime password")
		}
		if _, err = admin.Exec(ctx, "ALTER ROLE anime_curator PASSWORD '"+state.keys.Curator+"'"); err != nil {
			return bad("could not set the local curator password")
		}
	}
	db, err := postgres.Open(ctx, dsn("anime_runtime", state.keys.Runtime))
	if err != nil {
		return bad("could not open PostgreSQL with the restricted runtime role")
	}
	curator, err := pgx.Connect(ctx, dsn("anime_curator", state.keys.Curator))
	if err != nil {
		db.Close()
		return bad("could not open PostgreSQL with the restricted curator role")
	}
	ok = true
	return admin, curator, db, stop, nil
}
