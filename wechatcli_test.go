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

func newTestWeChatCLI(t *testing.T, port int) *WeChatCLI {
	t.Helper()
	return NewWeChatCLI(tempCLI(t), port, "host.docker.internal", 2*time.Second)
}

func TestOpenAlreadyOpenDoesNotRunCLI(t *testing.T) {
	port := freePort(t)
	listener := listenOn(t, port)
	defer listener.Close()

	a := newTestWeChatCLI(t, port)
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
	a := newTestWeChatCLI(t, port)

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
	a := newTestWeChatCLI(t, port)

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
	a := newTestWeChatCLI(t, freePort(t))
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
	a := newTestWeChatCLI(t, freePort(t))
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
	a := newTestWeChatCLI(t, freePort(t))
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
	a := newTestWeChatCLI(t, freePort(t))
	_, err := a.Open(filepath.Join(t.TempDir(), "does-not-exist"))
	if err == nil || !strings.Contains(err.Error(), "not accessible") {
		t.Fatalf("error = %v, want inaccessible project error", err)
	}
}

func TestOpenRequiresExistingCLI(t *testing.T) {
	a := newTestWeChatCLI(t, freePort(t))
	a.CLIPath = filepath.Join(t.TempDir(), "cli.bat")

	_, err := a.Open(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "CLI not found") {
		t.Fatalf("error = %v, want CLI not found error", err)
	}
}

func TestStatus(t *testing.T) {
	port := freePort(t)
	a := newTestWeChatCLI(t, port)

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

func TestOpenOnPortOverride(t *testing.T) {
	defaultPort := freePort(t)
	customPort := freePort(t)
	a := newTestWeChatCLI(t, defaultPort)
	listeners := make(chan net.Listener, 1)
	var got []string
	a.run = func(_ context.Context, args []string) (string, error) {
		got = append([]string(nil), args...)
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(customPort)))
		if err != nil {
			return "", err
		}
		listeners <- l
		return "", nil
	}
	t.Cleanup(func() {
		select {
		case l := <-listeners:
			l.Close()
		default:
		}
	})

	state, err := a.OpenOnPort(t.TempDir(), customPort)
	if err != nil {
		t.Fatalf("OpenOnPort: %v", err)
	}
	if state.Port != customPort || !state.Open || !state.Launched {
		t.Errorf("unexpected state: %+v", state)
	}
	if want := fmt.Sprintf("ws://host.docker.internal:%d", customPort); state.WSEndpoint != want {
		t.Errorf("wsEndpoint = %q, want %q", state.WSEndpoint, want)
	}
	wantArgs := "--auto-port " + strconv.Itoa(customPort)
	if joined := strings.Join(got, " "); !strings.Contains(joined, wantArgs) {
		t.Errorf("args = %q, want %q", joined, wantArgs)
	}
	if status := a.Status(); status.Open || status.Port != defaultPort {
		t.Errorf("default port status = %+v, want closed on %d", status, defaultPort)
	}
	if status := a.StatusOnPort(customPort); !status.Open || status.Project == "" {
		t.Errorf("custom port status = %+v, want open with project", status)
	}
}

func TestRunCommandPassesSubcommandThrough(t *testing.T) {
	a := newTestWeChatCLI(t, freePort(t))
	var got []string
	a.runRaw = func(_ context.Context, args []string) (string, string, int, error) {
		got = args
		return "stdout text", "stderr text", 7, nil
	}

	out, err := a.RunCommand(context.Background(), "close", []string{"--project", `C:\work\app`}, 0)
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if want := []string{"close", "--project", `C:\work\app`}; !equalStrings(got, want) {
		t.Errorf("argv = %q, want %q", got, want)
	}
	if out.ExitCode != 7 || out.Stdout != "stdout text" || out.Stderr != "stderr text" {
		t.Errorf("output = %+v", out)
	}
	if out.Truncated {
		t.Error("unexpected truncation")
	}
}

func TestRunCommandRejectsInvalidInput(t *testing.T) {
	a := newTestWeChatCLI(t, freePort(t))
	if _, err := a.RunCommand(context.Background(), "--help", nil, 0); err == nil {
		t.Error("leading-dash command should be rejected")
	}
	if _, err := a.RunCommand(context.Background(), "bad/command", nil, 0); err == nil {
		t.Error("slash in command should be rejected")
	}
	if _, err := a.RunCommand(context.Background(), "close", []string{"--project", "a\x00b"}, 0); err == nil {
		t.Error("NUL in args should be rejected")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestOpenAutoExtraFlagsArePassedThrough(t *testing.T) {
	port := freePort(t)
	a := newTestWeChatCLI(t, port)
	var got []string
	listener := make(chan net.Listener, 1)
	a.run = func(_ context.Context, args []string) (string, error) {
		got = append([]string(nil), args...)
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return "", err
		}
		listener <- l
		return "", nil
	}
	t.Cleanup(func() {
		select {
		case l := <-listener:
			l.Close()
		default:
		}
	})

	state, err := a.OpenOnPortContext(context.Background(), t.TempDir(), 0, []string{"--auto-account", "touristappid"})
	if err != nil {
		t.Fatalf("OpenOnPortContext: %v", err)
	}
	if !state.Open {
		t.Fatalf("state = %+v", state)
	}
	want := []string{"auto", "--project", "", "--auto-port", strconv.Itoa(port), "--auto-account", "touristappid"}
	if len(got) != len(want) {
		t.Fatalf("args = %v, want %v", got, want)
	}
	for i := range want {
		if want[i] == "" {
			continue
		}
		if got[i] != want[i] {
			t.Errorf("args[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestOpenRejectsTrustProject(t *testing.T) {
	port := freePort(t)
	a := newTestWeChatCLI(t, port)
	_, err := a.OpenOnPortContext(context.Background(), t.TempDir(), 0, []string{"--trust-project"})
	if err == nil || !strings.Contains(err.Error(), "--trust-project is not allowed") {
		t.Fatalf("err = %v, want --trust-project rejection", err)
	}
}

func TestRunCommandRejectsUnsupportedCommand(t *testing.T) {
	a := newTestWeChatCLI(t, freePort(t))
	_, err := a.RunCommand(context.Background(), "deploy", nil, 0)
	if err == nil || !strings.Contains(err.Error(), "unsupported cli command") {
		t.Fatalf("err = %v, want unsupported cli command", err)
	}
	if _, err := a.RunCommand(context.Background(), "close", nil, 601); err == nil {
		t.Fatal("timeoutSeconds above 600 should fail")
	}
}

func TestWSEndpointFromAdvertiseHost(t *testing.T) {
	a := NewWeChatCLI(tempCLI(t), 9420, "", time.Second)
	if got := a.wsEndpoint(context.Background(), 9420); got != "ws://127.0.0.1:9420" {
		t.Fatalf("fallback wsEndpoint = %q", got)
	}
	ctx := context.WithValue(context.Background(), advertiseHostKey{}, "bridge.example")
	if got := a.wsEndpoint(ctx, 9420); got != "ws://bridge.example:9420" {
		t.Fatalf("derived wsEndpoint = %q", got)
	}
}
