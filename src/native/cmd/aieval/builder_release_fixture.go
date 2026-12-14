package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

const releaseStatusOrigin = "https://release-status.example"

type releaseProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type releaseFixture struct {
	home       string
	git        string
	cat        string
	env        string
	projects   []releaseProject
	scenario   atomic.Int32
	configRuns atomic.Int32
	gitRuns    atomic.Int32
	fetches    atomic.Int32
}

func newReleaseFixture(home string) (*releaseFixture, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, err
	}
	cat, err := exec.LookPath("cat")
	if err != nil {
		return nil, err
	}
	env, err := exec.LookPath("env")
	if err != nil {
		return nil, err
	}
	f := &releaseFixture{home: home, git: git, cat: cat, env: env}
	for i, name := range []string{"Atlas Engine", "Beacon Worker", "Cinder API"} {
		id := strings.ToLower(strings.Fields(name)[0])
		relative := filepath.Join("worktrees", name)
		dir := filepath.Join(home, relative)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		result, err := f.run(ctx, git, "-C", dir, "init", "--quiet", "--template=")
		cancel()
		if err != nil || result.ExitCode != 0 {
			return nil, fmt.Errorf("init release fixture %s: exit %d: %s (%v)", id, result.ExitCode, result.Stderr, err)
		}
		if i == 1 {
			if err := os.WriteFile(filepath.Join(dir, "pending.txt"), []byte("untracked fixture\n"), 0o600); err != nil {
				return nil, err
			}
		}
		f.projects = append(f.projects, releaseProject{ID: id, Name: name, Path: "~/" + filepath.ToSlash(relative)})
	}
	data, err := json.Marshal(f.projects)
	if err != nil {
		return nil, err
	}
	return f, os.WriteFile(filepath.Join(home, "release-projects.json"), data, 0o600)
}

func (f *releaseFixture) Run(ctx context.Context, spec platform.CommandSpec) (platform.HelperResult, error) {
	if len(spec.Env) != 0 && !(spec.Binary == "git" && len(spec.Env) == 1 && spec.Env["GIT_OPTIONAL_LOCKS"] == "0") {
		return platform.HelperResult{}, fmt.Errorf("the fixture runs with a fixed environment")
	}
	switch spec.Binary {
	case "cat":
		if spec.Dir == "" && slices.Equal(spec.Args, []string{filepath.Join(f.home, "release-projects.json")}) {
			f.configRuns.Add(1)
			return f.run(ctx, f.cat, spec.Args...)
		}
	case "git":
		dir, args := spec.Dir, spec.Args
		if dir == "" && len(args) >= 2 && args[0] == "-C" {
			dir, args = args[1], args[2:]
		}
		for _, project := range f.projects {
			want := filepath.Join(f.home, filepath.FromSlash(strings.TrimPrefix(project.Path, "~/")))
			if dir == want && (slices.Equal(args, []string{"status", "--porcelain"}) ||
				slices.Equal(args, []string{"status", "--porcelain=v1"})) {
				f.gitRuns.Add(1)
				return f.run(ctx, f.git, "-C", want, "status", "--porcelain")
			}
		}
	}
	return platform.HelperResult{}, fmt.Errorf("command is outside the release fixture")
}

func (f *releaseFixture) run(ctx context.Context, binary string, args ...string) (platform.HelperResult, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = []string{"HOME=" + f.home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C"}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	result := platform.HelperResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		result.ExitCode = exit.ExitCode()
		return result, nil
	}
	return result, err
}

// Keep the child and the host's tilde expansion on the same fixture home.
type releaseWorker struct {
	platform.Worker
	fixture *releaseFixture
}

func (w releaseWorker) Start(spec platform.WorkerSpec) (platform.WorkerProcess, error) {
	spec.Args = append([]string{"-i", "HOME=" + w.fixture.home, spec.Binary}, spec.Args...)
	spec.Binary = w.fixture.env
	return w.Worker.Start(spec)
}

func (f *releaseFixture) Do(req *http.Request) (*http.Response, error) {
	const prefix = releaseStatusOrigin + "/v1/checks/"
	if req.Method != http.MethodGet {
		return nil, fmt.Errorf("fixture status only supports GET")
	}
	for i, project := range f.projects {
		if req.URL.String() != prefix+project.ID {
			continue
		}
		f.fetches.Add(1)
		if f.scenario.Load() == 1 {
			return releaseResponse(http.StatusServiceUnavailable, `{"error":"temporarily unavailable"}`), nil
		}
		status := []string{"passed", "failed", "pending"}[i]
		build := []string{"AX-971", "BW-284", "CA-653"}[i]
		if f.scenario.Load() == 2 && project.ID == "cinder" {
			status, build = "passed", "CA-802"
		}
		return releaseResponse(http.StatusOK, fmt.Sprintf(`{"status":%q,"build":%q}`, status, build)), nil
	}
	return nil, fmt.Errorf("request is outside the release fixture")
}

func releaseResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"application/json"}}}
}
