package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// AutomationState is returned by both MCP tools.
type AutomationState struct {
	Open        bool   `json:"open"`
	Port        int    `json:"port"`
	WSEndpoint  string `json:"wsEndpoint"`
	Project     string `json:"project,omitempty"`
	AlreadyOpen bool   `json:"alreadyOpen,omitempty"`
	Launched    bool   `json:"launched,omitempty"`
	ElapsedMS   int64  `json:"elapsedMs,omitempty"`
}

// Automation checks and opens the WeChat DevTools automation port by invoking
// the DevTools CLI (cli.bat on Windows).
type Automation struct {
	CLIPath       string
	Port          int
	AdvertiseHost string
	Timeout       time.Duration

	mu            sync.Mutex
	stateMu       sync.RWMutex
	activeProject string
	run           func(context.Context, []string) (string, error)
}

func NewAutomation(cliPath string, port int, advertiseHost string, timeout time.Duration) *Automation {
	a := &Automation{
		CLIPath:       cliPath,
		Port:          port,
		AdvertiseHost: advertiseHost,
		Timeout:       timeout,
	}
	a.run = a.runCLI
	return a
}

// Status reports whether the automation port currently accepts connections.
// The project field is empty when the port was opened outside this bridge
// process (for example after a bridge restart).
func (a *Automation) Status() AutomationState {
	open := a.portOpen()

	a.stateMu.Lock()
	if !open {
		a.activeProject = ""
	}
	project := a.activeProject
	a.stateMu.Unlock()

	return AutomationState{
		Open:       open,
		Port:       a.Port,
		WSEndpoint: a.wsEndpoint(),
		Project:    project,
	}
}

// Open makes sure the automation port is open for the given project. It is
// idempotent: if the port already accepts connections, the CLI is not invoked.
//
// WeChat DevTools reliably automates one project per IDE instance. Opening a
// different project while the port is open for another one returns an error
// instead of silently connecting the caller to the wrong project.
func (a *Automation) Open(project string) (AutomationState, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		return AutomationState{}, errors.New("project is required: pass the Windows path of the mini program project to open_automation")
	}
	absProject, err := filepath.Abs(project)
	if err != nil {
		return AutomationState{}, fmt.Errorf("invalid project path %q: %w", project, err)
	}
	if _, err := os.Stat(absProject); err != nil {
		return AutomationState{}, fmt.Errorf("project path %q is not accessible from the bridge host (it must be a Windows path that DevTools can open): %w", absProject, err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.stateMu.RLock()
	activeProject := a.activeProject
	a.stateMu.RUnlock()

	state := AutomationState{Port: a.Port, WSEndpoint: a.wsEndpoint(), Project: activeProject}
	if a.portOpen() {
		if activeProject != "" && !samePath(activeProject, absProject) {
			return AutomationState{}, fmt.Errorf("automation port %d is already open for project %q; WeChat DevTools automates one project per IDE instance, so close that project's automation before opening %q", a.Port, activeProject, absProject)
		}
		state.Open = true
		state.AlreadyOpen = true
		state.Project = activeProject
		return state, nil
	}

	if a.CLIPath == "" {
		return AutomationState{}, errors.New(`wechat devtools CLI is not configured: start the bridge with --wechat-cli "C:\Program Files (x86)\Tencent\微信web开发者工具\cli.bat"`)
	}
	if _, err := os.Stat(a.CLIPath); err != nil {
		return AutomationState{}, fmt.Errorf("wechat devtools CLI not found at %q: %w", a.CLIPath, err)
	}

	args := []string{"auto", "--project", absProject, "--auto-port", strconv.Itoa(a.Port)}
	started := time.Now()

	// Run the CLI independently of the caller's context: the MCP request is
	// done as soon as the port is open, but the CLI process may still be
	// finishing its work and must not be killed at that point.
	launchCtx, cancel := context.WithTimeout(context.Background(), a.Timeout)
	type cliResult struct {
		out string
		err error
	}
	results := make(chan cliResult, 1)
	go func() {
		defer cancel()
		out, err := a.run(launchCtx, args)
		results <- cliResult{out: out, err: err}
	}()

	deadline := time.NewTimer(a.Timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		if a.portOpen() {
			a.stateMu.Lock()
			a.activeProject = absProject
			a.stateMu.Unlock()

			state.Open = true
			state.Launched = true
			state.Project = absProject
			state.ElapsedMS = time.Since(started).Milliseconds()
			return state, nil
		}
		select {
		case r := <-results:
			results = nil // stop selecting on this channel
			if r.err != nil {
				cancel()
				return AutomationState{}, fmt.Errorf("wechat devtools CLI failed: %w%s", r.err, formatCLIOutput(r.out))
			}
			// The CLI exited successfully; the IDE may still be starting, so
			// keep polling until the port opens or the timeout expires.
		case <-ticker.C:
		case <-deadline.C:
			cancel()
			var out string
			select {
			case r := <-results:
				out = r.out
			default:
			}
			return AutomationState{}, fmt.Errorf("timed out after %s waiting for the automation port %d; check that DevTools is logged in, CLI/HTTP calls are enabled in Settings > Security, and the project opens without a blocking dialog%s", a.Timeout, a.Port, formatCLIOutput(out))
		}
	}
}

func (a *Automation) wsEndpoint() string {
	host := a.AdvertiseHost
	if host == "" {
		host = "127.0.0.1"
	}
	return fmt.Sprintf("ws://%s:%d", host, a.Port)
}

func (a *Automation) portOpen() bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (a *Automation) runCLI(ctx context.Context, args []string) (string, error) {
	out, err := a.command(ctx, args).CombinedOutput()
	return string(out), err
}

func (a *Automation) command(ctx context.Context, args []string) *exec.Cmd {
	if runtime.GOOS == "windows" && isBatchFile(a.CLIPath) {
		// A .bat/.cmd file cannot be started by CreateProcess directly. Going
		// through "cmd /c call" also keeps Go's argv quoting, which cmd would
		// otherwise mangle when the CLI path contains spaces.
		return exec.CommandContext(ctx, "cmd.exe", append([]string{"/c", "call", a.CLIPath}, args...)...)
	}
	return exec.CommandContext(ctx, a.CLIPath, args...)
}

func isBatchFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".bat", ".cmd":
		return true
	}
	return false
}

// samePath compares two absolute project paths, ignoring case on Windows.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func formatCLIOutput(out string) string {
	out = strings.TrimSpace(out)
	if out == "" {
		return ""
	}
	const max = 4000
	if r := []rune(out); len(r) > max {
		out = "..." + string(r[len(r)-max:])
	}
	return "\ncli output:\n" + out
}
