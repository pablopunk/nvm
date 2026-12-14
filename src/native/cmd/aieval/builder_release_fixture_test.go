package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

func TestReleaseFixtureIntegrations(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the release fixture is exercised in the Linux eval rig")
	}
	home := t.TempDir()
	fixture, err := newReleaseFixture(home)
	if err != nil {
		t.Fatal(err)
	}
	spec := platform.CommandSpec{Binary: "cat", Args: []string{filepath.Join(home, "release-projects.json")}}
	result, err := fixture.Run(t.Context(), spec)
	var projects []releaseProject
	if err != nil || result.ExitCode != 0 || json.Unmarshal(result.Stdout, &projects) != nil || len(projects) != 3 {
		t.Fatalf("read fixture projects = %q, exit %d, error %v", result.Stdout, result.ExitCode, err)
	}
	for i, project := range projects {
		dir := filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(project.Path, "~/")))
		result, err := fixture.Run(t.Context(), platform.CommandSpec{
			Binary: "git",
			Args:   []string{"-C", dir, "status", "--porcelain"},
			Env:    map[string]string{"GIT_OPTIONAL_LOCKS": "0"},
		})
		if dirty := len(result.Stdout) != 0; err != nil || result.ExitCode != 0 || dirty != (i == 1) {
			t.Errorf("%s status = %q, exit %d, error %v", project.ID, result.Stdout, result.ExitCode, err)
		}
	}
	spec.Env = map[string]string{"LANG": "other"}
	if _, err := fixture.Run(t.Context(), spec); err == nil {
		t.Error("changing the fixture environment was accepted")
	}
	if _, err := fixture.Run(t.Context(), platform.CommandSpec{Binary: "git", Args: []string{"--version"}}); err == nil {
		t.Error("unlisted git command was accepted")
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, releaseStatusOrigin+"/v1/checks/cinder", nil)
	if err != nil {
		t.Fatal(err)
	}
	for scenario, want := range []struct {
		code  int
		build string
	}{{http.StatusOK, "CA-653"}, {http.StatusServiceUnavailable, ""}, {http.StatusOK, "CA-802"}} {
		fixture.scenario.Store(int32(scenario))
		reply, err := fixture.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var payload struct{ Build string }
		err = json.NewDecoder(reply.Body).Decode(&payload)
		_ = reply.Body.Close()
		if err != nil || reply.StatusCode != want.code || payload.Build != want.build {
			t.Errorf("scenario %d returned HTTP %d, build %q, error %v", scenario, reply.StatusCode, payload.Build, err)
		}
	}
}

func TestReleaseWorkerUsesFixtureHome(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the release fixture is exercised in the Linux eval rig")
	}
	fixture, err := newReleaseFixture(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	worker := releaseWorker{Worker: real.NewWorker(), fixture: fixture}
	process, err := worker.Start(platform.WorkerSpec{Binary: fixture.env})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = process.Kill() }()
	line, readErr := process.ReadLine()
	_, eof := process.ReadLine()
	exit, waitErr := process.Wait()
	if readErr != nil || string(line) != "HOME="+fixture.home || !errors.Is(eof, io.EOF) || exit != 0 || waitErr != nil {
		t.Fatalf("worker output = %q (%v), next line = %v, wait = %d (%v)", line, readErr, eof, exit, waitErr)
	}
}

func TestReleaseFixtureCapabilities(t *testing.T) {
	extensions := managerExtensions{fixtureCapabilitiesOnly: true}
	for _, tt := range []struct {
		capabilities string
		allowed      bool
	}{
		{`["shell","network"]`, true},
		{`["shell","desktop.files"]`, false},
	} {
		files := map[string][]byte{"extension.json": []byte(`{"capabilities":` + tt.capabilities + `}`)}
		if err := extensions.checkFixtureCapabilities(files); (err == nil) != tt.allowed {
			t.Errorf("capabilities %s: %v", tt.capabilities, err)
		}
	}
}
