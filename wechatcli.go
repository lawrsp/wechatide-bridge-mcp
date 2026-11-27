package main

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//go:embed wechatide-bridge-skills/cli
var cliSkillFS embed.FS

var cliSkill = skillGroup{
	Name:    "cli",
	FS:      cliSkillFS,
	Root:    "wechatide-bridge-skills/cli",
	URIBase: "cli://skill/",
}

// WeChatCLIState is returned by the cli tool for auto.
type WeChatCLIState struct {
	Open        bool   `json:"open,omitempty"`
	Port        int    `json:"port,omitempty"`
	WSEndpoint  string `json:"wsEndpoint,omitempty"`
	Project     string `json:"project,omitempty"`
	AlreadyOpen bool   `json:"alreadyOpen,omitempty"`
	Launched    bool   `json:"launched,omitempty"`
	ElapsedMS   int64  `json:"elapsedMs,omitempty"`
}

// WeChatCLI forwards native WeChat DevTools CLI calls on the bridge host and
// opens the automation port for the cli auto command.
type WeChatCLI struct {
	CLIPath       string
	Port          int
	AdvertiseHost string
	Timeout       time.Duration

	mu            sync.Mutex
	stateMu       sync.RWMutex
	activePort    int
	activeProject string
	run           func(context.Context, []string) (string, error)
	runRaw        func(context.Context, []string) (string, string, int, error)
}

func NewWeChatCLI(cliPath string, port int, advertiseHost string, timeout time.Duration) *WeChatCLI {
	a := &WeChatCLI{
		CLIPath:       cliPath,
		Port:          port,
		AdvertiseHost: advertiseHost,
		Timeout:       timeout,
	}
	a.run = a.runCLI
	a.runRaw = a.runCLIStreams
	return a
}

// Status reports whether the bridge's configured automation port currently
// accepts connections.
func (a *WeChatCLI) Status() WeChatCLIState {
	return a.StatusOnPort(0)
}

// StatusOnPort reports whether the given automation port accepts connections.
// A zero port means the bridge's configured default (-auto-port).
func (a *WeChatCLI) StatusOnPort(port int) WeChatCLIState {
	p := a.effectivePort(port)
	open := a.portOpen(p)

	a.stateMu.Lock()
	if !open && a.activePort == p {
		a.activePort = 0
		a.activeProject = ""
	}
	project := ""
	if a.activePort == p {
		project = a.activeProject
	}
	a.stateMu.Unlock()

	return WeChatCLIState{
		Open:       open,
		Port:       p,
		WSEndpoint: a.wsEndpoint(context.Background(), p),
		Project:    project,
	}
}

// Open makes sure the bridge's configured automation port is open for the
// given project. It is idempotent: if the port already accepts connections,
// the CLI is not invoked.
func (a *WeChatCLI) Open(project string) (WeChatCLIState, error) {
	return a.open(context.Background(), project, 0, nil)
}

// OpenOnPort is Open with an optional per-call port override. A zero port means
// the bridge's configured default (-auto-port).
func (a *WeChatCLI) OpenOnPort(project string, port int) (WeChatCLIState, error) {
	return a.open(context.Background(), project, port, nil)
}

// OpenOnPortContext is OpenOnPort with request context (used to derive the
// advertised host from the MCP request) and extra CLI flags that are passed
// through to `cli auto`.
func (a *WeChatCLI) OpenOnPortContext(ctx context.Context, project string, port int, extra []string) (WeChatCLIState, error) {
	return a.open(ctx, project, port, extra)
}

// WeChat DevTools reliably automates one project per IDE instance. Opening a
// different project (or a second port) while an automation port is open for
// another project returns an error instead of silently connecting the caller to
// the wrong project.
func (a *WeChatCLI) open(ctx context.Context, project string, port int, extra []string) (WeChatCLIState, error) {
	if err := validateAutoExtra(extra); err != nil {
		return WeChatCLIState{}, err
	}
	p := a.effectivePort(port)
	project = strings.TrimSpace(project)
	if project == "" {
		return WeChatCLIState{}, errors.New("project is required: pass --project <host-visible path> to the cli tool's auto command")
	}
	absProject, err := filepath.Abs(project)
	if err != nil {
		return WeChatCLIState{}, fmt.Errorf("invalid project path %q: %w", project, err)
	}
	if _, err := os.Stat(absProject); err != nil {
		return WeChatCLIState{}, fmt.Errorf("project path %q is not accessible from the bridge host (it must be a path DevTools can open on that host): %w", absProject, err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.stateMu.RLock()
	activePort, activeProject := a.activePort, a.activeProject
	a.stateMu.RUnlock()

	state := WeChatCLIState{Port: p, WSEndpoint: a.wsEndpoint(ctx, p), Project: activeProject}
	if a.portOpen(p) {
		if activePort == p && activeProject != "" && !samePath(activeProject, absProject) {
			return WeChatCLIState{}, fmt.Errorf("automation port %d is already open for project %q; WeChat DevTools automates one project per IDE instance, so close that project's automation before opening %q", p, activeProject, absProject)
		}
		state.Open = true
		state.AlreadyOpen = true
		if activePort == p {
			state.Project = activeProject
		} else {
			state.Project = ""
		}
		return state, nil
	}

	if activePort != 0 && activePort != p && a.portOpen(activePort) {
		return WeChatCLIState{}, fmt.Errorf("automation port %d is already open for project %q; close that project's automation before opening port %d", activePort, activeProject, p)
	}

	if a.CLIPath == "" {
		return WeChatCLIState{}, errors.New(`wechat devtools CLI is not configured: start the bridge with -cli-path <path to cli.bat or cli>`)
	}
	if _, err := os.Stat(a.CLIPath); err != nil {
		if _, lookErr := exec.LookPath(a.CLIPath); lookErr != nil {
			return WeChatCLIState{}, fmt.Errorf("wechat devtools CLI not found at %q (not a file and not on PATH): %w", a.CLIPath, err)
		}
	}

	args := []string{"auto", "--project", absProject, "--auto-port", strconv.Itoa(p)}
	args = append(args, extra...)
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
		if a.portOpen(p) {
			a.stateMu.Lock()
			a.activePort = p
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
				return WeChatCLIState{}, fmt.Errorf("wechat devtools CLI failed: %w%s", r.err, formatCLIOutput(r.out))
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
			return WeChatCLIState{}, fmt.Errorf("timed out after %s waiting for the automation port %d; check that DevTools is logged in, CLI/HTTP calls are enabled in Settings > Security, and the project opens without a blocking dialog%s", a.Timeout, p, formatCLIOutput(out))
		}
	}
}

// effectivePort returns the per-call port, or the bridge default when port is 0.
func (a *WeChatCLI) effectivePort(port int) int {
	if port == 0 {
		return a.Port
	}
	return port
}

func (a *WeChatCLI) wsEndpoint(ctx context.Context, port int) string {
	host := strings.TrimSpace(a.AdvertiseHost)
	if host == "" {
		host = advertiseHostFromContext(ctx)
	}
	if host == "" {
		host = "127.0.0.1"
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return "ws://" + net.JoinHostPort(host, strconv.Itoa(port))
}

func (a *WeChatCLI) portOpen(port int) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (a *WeChatCLI) runCLI(ctx context.Context, args []string) (string, error) {
	out, err := a.command(ctx, args).CombinedOutput()
	return string(out), err
}

func (a *WeChatCLI) runCLIStreams(ctx context.Context, args []string) (string, string, int, error) {
	var stdout, stderr bytes.Buffer
	cmd := a.command(ctx, args)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout.String(), stderr.String(), exitErr.ExitCode(), nil
	}
	return stdout.String(), stderr.String(), -1, err
}

func (a *WeChatCLI) command(ctx context.Context, args []string) *exec.Cmd {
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

type cliInput struct {
	Tool           string   `json:"tool" jsonschema:"cli subcommand to run: auto, open, close, login, preview, upload or quit"`
	Args           []string `json:"args,omitempty" jsonschema:"raw arguments passed to the subcommand, for example [\"--project\", \"C:\\\\work\\\\app\"]"`
	TimeoutSeconds int      `json:"timeoutSeconds,omitempty" jsonschema:"optional timeout in seconds for non-auto commands (1-600), defaults to the bridge's -cli-timeout"`
}

// cliOutput is the result of cli. For auto it carries the automation state;
// for every other subcommand it carries the CLI's exit code and output.
type cliOutput struct {
	WeChatCLIState
	ExitCode   int    `json:"exitCode"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	DurationMS int64  `json:"durationMs,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
}

var supportedCLICommands = map[string]bool{
	"auto":    true,
	"open":    true,
	"close":   true,
	"login":   true,
	"preview": true,
	"upload":  true,
	"quit":    true,
}

func supportedCLICommandList() string {
	return "auto, open, close, login, preview, upload, quit"
}

func validCLICommand(s string) bool {
	return supportedCLICommands[s]
}

// RunCommand passes one subcommand and its arguments straight to cli.bat and
// returns the CLI's exit code and output. A non-zero exit code is data, not an
// error; errors are reserved for invalid input, start failures and timeouts.
func (a *WeChatCLI) RunCommand(ctx context.Context, tool string, args []string, timeoutSeconds int) (cliOutput, error) {
	tool = strings.TrimSpace(tool)
	if tool == "auto" {
		return cliOutput{}, errors.New("cli auto is handled by the auto path and cannot be run through RunCommand")
	}
	if !validCLICommand(tool) {
		return cliOutput{}, fmt.Errorf("unsupported cli command %q (supported: %s)", tool, supportedCLICommandList())
	}
	for _, arg := range args {
		if strings.ContainsRune(arg, 0) {
			return cliOutput{}, errors.New("args must not contain NUL bytes")
		}
	}
	timeout := a.Timeout
	if timeoutSeconds < 0 || timeoutSeconds > 600 {
		return cliOutput{}, errors.New("timeoutSeconds must be between 1 and 600")
	}
	if timeoutSeconds > 0 {
		timeout = time.Duration(timeoutSeconds) * time.Second
	}
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	started := time.Now()
	stdout, stderr, code, err := a.runRaw(runCtx, append([]string{tool}, args...))
	elapsed := time.Since(started).Milliseconds()
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return cliOutput{}, fmt.Errorf("cli %s timed out after %s", tool, timeout)
		}
		if runCtx.Err() != nil {
			return cliOutput{}, fmt.Errorf("cli %s canceled: %w", tool, runCtx.Err())
		}
		return cliOutput{}, fmt.Errorf("run cli %s: %w", tool, err)
	}
	stdout, truncOut := clipOutput(stdout)
	stderr, truncErr := clipOutput(stderr)
	return cliOutput{
		ExitCode:   code,
		Stdout:     stdout,
		Stderr:     stderr,
		DurationMS: elapsed,
		Truncated:  truncOut || truncErr,
	}, nil
}

// parseAutoArgs parses the flags of the CLI's auto subcommand. It supports both
// "--flag value" and "--flag=value".
func validateAutoExtra(extra []string) error {
	for _, arg := range extra {
		if arg == "--trust-project" || strings.HasPrefix(arg, "--trust-project=") {
			return errors.New("--trust-project is not allowed: the bridge refuses to auto-trust projects")
		}
	}
	return nil
}

func parseAutoArgs(args []string) (project string, port int, extra []string, err error) {
	for i := 0; i < len(args); i++ {
		original := args[i]
		name, value := original, ""
		if k, v, ok := strings.Cut(original, "="); ok {
			name, value = k, v
		}
		switch name {
		case "--project":
			if value == "" {
				i++
				if i >= len(args) {
					return "", 0, nil, fmt.Errorf("--project requires a value")
				}
				value = args[i]
			}
			project = value
		case "--trust-project":
			return "", 0, nil, errors.New("--trust-project is not allowed: the bridge refuses to auto-trust projects")
		case "--auto-port":
			if value == "" {
				i++
				if i >= len(args) {
					return "", 0, nil, fmt.Errorf("--auto-port requires a value")
				}
				value = args[i]
			}
			n, convErr := strconv.Atoi(value)
			if convErr != nil || n < 1 || n > 65535 {
				return "", 0, nil, fmt.Errorf("invalid --auto-port %q: must be 1-65535", value)
			}
			port = n
		default:
			extra = append(extra, original)
		}
	}
	if project == "" {
		return "", 0, nil, errors.New("auto requires --project <host-visible path>")
	}
	return project, port, extra, nil
}

// Register adds the cli tool and its bundled skill to server.
func (a *WeChatCLI) Register(server *mcp.Server) error {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "cli",
		Description: "Forward one WeChat DevTools CLI call to cli.bat on the bridge host. tool is the subcommand (supported: auto, open, close, login, preview, upload, quit) and args are the original CLI arguments. tool=auto is special: it opens the automation port (--project <host path> required, --auto-port <port> optional, defaults to -auto-port), waits until the port is reachable, and returns open, port, project and wsEndpoint for miniprogram-automator connect(). Other subcommands run as-is and return exitCode, stdout, stderr; a non-zero exit is a tool error. Extra auto flags such as --auto-account are passed through; --trust-project is rejected.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in cliInput) (*mcp.CallToolResult, cliOutput, error) {
		tool := strings.TrimSpace(in.Tool)
		if tool == "" {
			return nil, cliOutput{}, errors.New("tool is required: pass a cli.bat subcommand, for example auto")
		}
		if tool == "auto" {
			project, port, extra, err := parseAutoArgs(in.Args)
			if err != nil {
				return nil, cliOutput{}, err
			}
			state, err := a.OpenOnPortContext(ctx, project, port, extra)
			if err != nil {
				log.Printf("cli auto failed: project=%q port=%d: %v", project, port, err)
				return nil, cliOutput{}, err
			}
			log.Printf("cli auto: project=%q open=%v alreadyOpen=%v launched=%v elapsedMs=%d", state.Project, state.Open, state.AlreadyOpen, state.Launched, state.ElapsedMS)
			return nil, cliOutput{WeChatCLIState: state, DurationMS: state.ElapsedMS}, nil
		}
		out, err := a.RunCommand(ctx, tool, in.Args, in.TimeoutSeconds)
		if err != nil {
			log.Printf("cli %s failed: %v", tool, err)
			return nil, cliOutput{}, err
		}
		log.Printf("cli %s: exitCode=%d durationMs=%d", tool, out.ExitCode, out.DurationMS)
		return &mcp.CallToolResult{IsError: out.ExitCode != 0}, out, nil
	})

	addSkillTool(server, cliSkill)
	return registerSkillResources(server, cliSkill)
}
