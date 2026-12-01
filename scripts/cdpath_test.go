package scripts

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// startWithCDPATH starts the script as scripts/<name>, with the top of its
// repository as the current directory, and with a CDPATH that names another
// directory that has scripts/. A path that begins with "." or "/" would not
// use CDPATH.
func startWithCDPATH(t *testing.T, top, name string, env []string, args ...string) *waitRun {
	t.Helper()
	other := t.TempDir()
	if err := os.Mkdir(filepath.Join(other, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("scripts/"+name, args...)
	command.Dir = top
	command.Env = append(append([]string{}, env...), "CDPATH="+other)
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	command.Stderr = command.Stdout
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	return &waitRun{t: t, command: command, lines: bufio.NewScanner(stdout)}
}

// realPath returns the path without a symbolic link, as the scripts see
// their current directory.
func realPath(t *testing.T, path string) string {
	t.Helper()
	absolute, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

// recordGoDirectory makes the fake go write its current directory to the
// file CALLS, before it does what it did.
func (r *replace) recordGoDirectory() {
	r.t.Helper()
	path := filepath.Join(r.bin, "go")
	script := strings.Replace(mustRead(r.t, path), "#!/bin/sh\n", "#!/bin/sh\necho \"directory of go: $(pwd -P)\" >>\"$CALLS\"\n", 1)
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		r.t.Fatal(err)
	}
}

// wantGoDirectory fails when go did not run in the directory.
func (r *replace) wantGoDirectory(want string) {
	r.t.Helper()
	if calls := r.called(); !strings.Contains(calls, "directory of go: "+want+"\n") {
		r.t.Errorf("go did not run in %s:\n%s", want, calls)
	}
}

func TestInstall_WorksOnItsOwnRepositoryWithCDPATH(t *testing.T) {
	i := newInstall(t)
	i.recordGoDirectory()
	top := realPath(t, "..")

	out, code := startWithCDPATH(t, top, "install.sh", []string{
		"PATH=" + i.bin, "HOME=" + i.health.dir, "CALLS=" + i.calls,
	}, "--prefix", i.prefix).end()

	if code != 0 {
		t.Errorf("exit code = %d, want 0\n%s", code, out)
	}
	i.wantGoDirectory(top)
	i.wantBinary("the new binary\n")
}

func TestLiveScenario_WorksOnItsOwnRepositoryWithCDPATH(t *testing.T) {
	l := newLive(t)
	l.recordGoDirectory()
	top := realPath(t, "..")

	run := startWithCDPATH(t, top, "live-scenario.sh", []string{
		"PATH=" + l.bin, "HOME=" + l.health.dir, "CALLS=" + l.calls,
		"HOST_CONFIG=" + l.hostConfig, "DURING_TEST=" + l.duringTest,
		"CUMIN_LIVE_SCENARIO_INTERVAL=0.05", "CUMIN_HEALTH_INTERVAL=0.05", "CUMIN_HEALTH_NOW=" + l.health.now,
	}, "--repo", "example/sandbox", "--config", l.sandboxConfig)
	l.endCumin(run)
	l.twoPolls(run)
	out, code := run.end()

	if code != 0 {
		t.Errorf("exit code = %d, want 0\n%s", code, out)
	}
	l.wantGoDirectory(top)
	l.wantHostSettings()
}

func TestRenderDiagrams_WorksOnItsOwnRepositoryWithCDPATH(t *testing.T) {
	d := newDiagrams(t)
	d.root = realPath(t, d.root)
	source := "@startuml one\nA -> B\n@enduml\n"
	d.write("docs/ja/designs/one.puml", source)
	d.write("docs/ja/designs/one.svg", rendered(source))

	out, code := startWithCDPATH(t, d.root, "render-diagrams.sh", d.env, "--check", "base").end()

	if code != 0 {
		t.Errorf("exit code = %d, want 0\n%s", code, out)
	}
	d.wantRenders("docs/ja/designs/one.puml")
}
