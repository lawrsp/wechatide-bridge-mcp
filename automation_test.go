package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// tempCLI creates a placeholder CLI file so Open's existence check passes.
func tempCLI(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cli.bat")
	if err := os.WriteFile(path, []byte("@echo off\r\n"), 0o600); err != nil {
		t.Fatalf("write fake cli: %v", err)
	}
	return path
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func listenOn(t *testing.T, port int) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatalf("listen on %d: %v", port, err)
	}
	return l
}

func newTestAutomation(t *testing.T, port int) *Automation {
	t.Helper()
	return NewAutomation(tempCLI(t), port, "host.docker.internal", 2*time.Second)
}

func TestOpenAlreadyOpenDoesNotRunCLI(t *testing.T) {
	port := freePort(t)
	listener := listenOn(t, port)
	defer listener.Close()

	a := newTestAutomation(t, port)
	called := false
	a.run = func(context.Context, []string) (string, error) {
		called = true
		return "", nil
	}

	state, err := a.Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if called {
		t.Error("CLI ran even though the automation port was already open")
	}
	if !state.Open || !state.AlreadyOpen || state.Launched {
		t.Errorf("unexpected state: %+v", state)
	}
	if state.Project != "" {
		t.Errorf("project = %q, want empty for a port opened outside this bridge", state.Project)
	}
	if want := fmt.Sprintf("ws://host.docker.internal:%d", port); state.WSEndpoint != want {
		t.Errorf("wsEndpoint = %q, want %q", state.WSEndpoint, want)
	}
}

func TestOpenRejectsDifferentProjectWhileOpen(t *testing.T) {
	port := freePort(t)
	projectA, projectB := t.TempDir(), t.TempDir()
	a := newTestAutomation(t, port)

	listeners := make(chan net.Listener, 1)
	t.Cleanup(func() {
		select {
		case l := <-listeners:
			l.Close()
		default:
		}
	})
	a.run = func(context.Context, []string) (string, error) {
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return "", err
		}
		listeners <- l
		return "", nil
	}

	state, err := a.Open(projectA)
	if err != nil {
		t.Fatalf("Open(%s): %v", projectA, err)
	}
	if state.Project != projectA {
		t.Errorf("project = %q, want %q", state.Project, projectA)
	}
	if got := a.Status().Project; got != projectA {
		t.Errorf("status project = %q, want %q", got, projectA)
	}

	_, err = a.Open(projectB)
	if err == nil || !strings.Contains(err.Error(), "already open for project") {
		t.Fatalf("error = %v, want different-project error", err)
	}
	if !strings.Contains(err.Error(), projectA) {
		t.Errorf("error %q does not name the open project", err)
	}
}

func TestOpenLaunchesCLIWithExpectedArgs(t *testing.T) {
	port := freePort(t)
	project := t.TempDir()
	a := newTestAutomation(t, port)

	listeners := make(chan net.Listener, 1)
	t.Cleanup(func() {
		select {
		case l := <-listeners:
			l.Close()
		default:
		}
	})
	a.run = func(_ context.Context, args []string) (string, error) {
		want := []string{"auto", "--project", project, "--auto-port", strconv.Itoa(port)}
		if strings.Join(args, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("cli args = %q, want %q", args, want)
		}
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return "", err
		}
		listeners <- l
		return "", nil
	}

	state, err := a.Open(project)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !state.Open || !state.Launched || state.AlreadyOpen {
		t.Errorf("unexpected state: %+v", state)
	}
	if state.ElapsedMS < 0 {
		t.Errorf("elapsedMs = %d", state.ElapsedMS)
	}
}

func TestOpenFailsWhenCLIFails(t *testing.T) {
	a := newTestAutomation(t, freePort(t))
	a.run = func(context.Context, []string) (string, error) {
		return "Error: please login to the devtools", errors.New("exit status 1")
	}

	_, err := a.Open(t.TempDir())
	if err == nil {
		t.Fatal("Open succeeded, want error")
	}
	for _, want := range []string{"exit status 1", "please login"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func TestOpenTimesOutWhenPortNeverOpens(t *testing.T) {
	a := newTestAutomation(t, freePort(t))
	a.Timeout = 300 * time.Millisecond
	a.run = func(context.Context, []string) (string, error) { return "", nil }

	start := time.Now()
	_, err := a.Open(t.TempDir())
	if err == nil {
		t.Fatal("Open succeeded, want timeout error")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("error = %v, want timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("Open took %s", elapsed)
	}
}

func TestOpenRequiresProject(t *testing.T) {
	a := newTestAutomation(t, freePort(t))
	a.run = func(context.Context, []string) (string, error) {
		t.Error("CLI must not run without a project")
		return "", nil
	}

	_, err := a.Open("")
	if err == nil || !strings.Contains(err.Error(), "project is required") {
		t.Fatalf("error = %v, want missing project error", err)
	}
}

func TestOpenRejectsMissingProjectPath(t *testing.T) {
	a := newTestAutomation(t, freePort(t))
	_, err := a.Open(filepath.Join(t.TempDir(), "does-not-exist"))
	if err == nil || !strings.Contains(err.Error(), "not accessible") {
		t.Fatalf("error = %v, want inaccessible project error", err)
	}
}

func TestOpenRequiresExistingCLI(t *testing.T) {
	a := newTestAutomation(t, freePort(t))
	a.CLIPath = filepath.Join(t.TempDir(), "cli.bat")

	_, err := a.Open(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "CLI not found") {
		t.Fatalf("error = %v, want CLI not found error", err)
	}
}

func TestStatus(t *testing.T) {
	port := freePort(t)
	a := newTestAutomation(t, port)

	if state := a.Status(); state.Open {
		t.Fatalf("status reports open before the port is listening: %+v", state)
	}

	listener := listenOn(t, port)
	defer listener.Close()

	state := a.Status()
	if !state.Open || state.Port != port || state.WSEndpoint != fmt.Sprintf("ws://host.docker.internal:%d", port) {
		t.Errorf("unexpected state: %+v", state)
	}
}

func TestIsBatchFile(t *testing.T) {
	for path, want := range map[string]bool{
		`C:\Program Files (x86)\Tencent\微信web开发者工具\cli.bat`: true,
		`C:\tools\cli.CMD`: true,
		`C:\tools\cli.exe`: false,
		`C:\tools\cli`:     false,
	} {
		if got := isBatchFile(path); got != want {
			t.Errorf("isBatchFile(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestFormatCLIOutputTruncates(t *testing.T) {
	out := formatCLIOutput(strings.Repeat("x", 5000))
	if want := 16 + 4000; len([]rune(out)) != want {
		t.Errorf("truncated output has %d runes, want %d", len([]rune(out)), want)
	}
	if !strings.HasPrefix(out, "\ncli output:\n...") {
		t.Errorf("truncated output has unexpected prefix: %q", out[:20])
	}
	if formatCLIOutput("   ") != "" {
		t.Error("blank output should format to empty string")
	}
}
