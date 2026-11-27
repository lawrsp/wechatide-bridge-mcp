package main

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//go:embed wechatide-bridge-skills/wechatide
var wechatideSkillFS embed.FS

var wechatideSkill = skillGroup{
	Name:    "wechatide",
	FS:      wechatideSkillFS,
	Root:    "wechatide-bridge-skills/wechatide",
	URIBase: "wechatide://skill/",
}

const maxWeChatIDEOutput = 64 << 10

// WeChatIDE proxies the wechatide CLI installed on the bridge host. The bridge
// runs there because the CLI can only drive a DevTools instance on the same
// desktop.
type WeChatIDE struct {
	Path          string
	DefaultClient string
	Timeout       time.Duration

	run func(context.Context, []string) (string, string, int, error)
}

func NewWeChatIDE(path, defaultClient string, timeout time.Duration) *WeChatIDE {
	w := &WeChatIDE{Path: path, DefaultClient: defaultClient, Timeout: timeout}
	w.run = w.runCLI
	return w
}

type wechatideInput struct {
	Client         string   `json:"client,omitempty" jsonschema:"agent product name passed to the CLI -c flag; defaults to the bridge configuration"`
	Tool           string   `json:"tool" jsonschema:"wechatide tool name, for example check_wechatide_status or open_project_window"`
	Args           []string `json:"args,omitempty" jsonschema:"arguments after the tool name, for example [\"--project\", \"C:\\\\work\\\\app\"]"`
	Token          string   `json:"token,omitempty" jsonschema:"optional CLI access token, passed as --token=<token>"`
	TimeoutSeconds int      `json:"timeoutSeconds,omitempty" jsonschema:"optional timeout in seconds for this call (maximum 600)"`
}

type wechatideOutput struct {
	ExitCode   int    `json:"exitCode"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	DurationMS int64  `json:"durationMs"`
	Truncated  bool   `json:"truncated,omitempty"`
}

// Run executes one CLI invocation and always returns the CLI output. A
// non-zero exit code is data, not an error: callers inspect exitCode and
// stderr to decide what to do. Errors are reserved for failures to start the
// CLI or for timeouts.
func (w *WeChatIDE) Run(ctx context.Context, in wechatideInput) (wechatideOutput, error) {
	client := strings.TrimSpace(in.Client)
	if client == "" {
		client = strings.TrimSpace(w.DefaultClient)
	}
	if client == "" {
		return wechatideOutput{}, errors.New("client is required: pass the agent product name (the CLI -c value) or start the bridge with -wechatide-client")
	}

	tool := strings.TrimSpace(in.Tool)
	if !validWeChatIDETool(tool) {
		return wechatideOutput{}, fmt.Errorf("invalid tool name %q: use a tool name from the wechatide skill (letters, digits and underscore)", in.Tool)
	}
	for _, arg := range in.Args {
		if strings.HasPrefix(arg, "--token") {
			return wechatideOutput{}, errors.New("do not pass --token in args; use the token field instead")
		}
		if strings.ContainsRune(arg, 0) {
			return wechatideOutput{}, errors.New("args must not contain NUL bytes")
		}
	}

	timeout := w.Timeout
	if in.TimeoutSeconds < 0 || in.TimeoutSeconds > 600 {
		return wechatideOutput{}, errors.New("timeoutSeconds must be between 0 and 600")
	}
	if in.TimeoutSeconds > 0 {
		timeout = time.Duration(in.TimeoutSeconds) * time.Second
	}
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	if w.Path == "" {
		return wechatideOutput{}, errors.New("wechatide CLI is not configured: start the bridge with -wechatide-path <path to wechatide>")
	}

	args := make([]string, 0, 4+len(in.Args))
	args = append(args, "-c", client, tool)
	args = append(args, in.Args...)
	if in.Token != "" {
		args = append(args, "--token="+in.Token)
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	started := time.Now()
	stdout, stderr, code, err := w.run(runCtx, args)
	out := wechatideOutput{ExitCode: code, DurationMS: time.Since(started).Milliseconds()}
	out.Stdout, out.Truncated = clipOutput(stdout)
	var stderrTruncated bool
	out.Stderr, stderrTruncated = clipOutput(stderr)
	out.Truncated = out.Truncated || stderrTruncated

	if errors.Is(runCtx.Err(), context.DeadlineExceeded) && code != 0 {
		msg := fmt.Sprintf("wechatide %s timed out after %s", tool, timeout)
		if out.Stderr != "" {
			msg += ": " + clipError(out.Stderr)
		}
		return out, errors.New(msg)
	}
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return out, fmt.Errorf("wechatide CLI %q was not found on the bridge host; install WeChat DevTools or pass -wechatide-path with the full path: %w", w.Path, err)
		}
		return out, fmt.Errorf("failed to run wechatide %q: %w", w.Path, err)
	}
	if runCtx.Err() != nil && code != 0 {
		return out, fmt.Errorf("wechatide %s was canceled: %w", tool, runCtx.Err())
	}
	return out, nil
}

func validWeChatIDETool(tool string) bool {
	if tool == "" {
		return false
	}
	for _, r := range tool {
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func clipOutput(s string) (string, bool) {
	if len(s) <= maxWeChatIDEOutput {
		return s, false
	}
	cut := s[:maxWeChatIDEOutput]
	if i := strings.LastIndexByte(cut, '\n'); i > 0 {
		cut = cut[:i]
	}
	return strings.ToValidUTF8(cut, "") + fmt.Sprintf("\n... (truncated, %d bytes total)", len(s)), true
}

func clipError(s string) string {
	const max = 2000
	if len(s) <= max {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(strings.ToValidUTF8(s[:max], "")) + "..."
}

func (w *WeChatIDE) runCLI(ctx context.Context, args []string) (string, string, int, error) {
	cmd, err := w.command(ctx, args)
	if err != nil {
		return "", "", -1, err
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout.String(), stderr.String(), exitErr.ExitCode(), nil
	}
	return stdout.String(), stderr.String(), -1, err
}

func (w *WeChatIDE) command(ctx context.Context, args []string) (*exec.Cmd, error) {
	path := w.Path
	if runtime.GOOS == "windows" {
		resolved, err := exec.LookPath(path)
		if err != nil {
			return nil, fmt.Errorf("wechatide CLI %q not found on PATH: %w", path, err)
		}
		path = resolved
		if isBatchFile(path) {
			// The DevTools installer may expose wechatide as a .cmd shim.
			// Batch files cannot be started by CreateProcess directly, and
			// "call" keeps cmd from stripping quotes around the shim path.
			return exec.CommandContext(ctx, "cmd.exe", append([]string{"/c", "call", path}, args...)...), nil
		}
	}
	return exec.CommandContext(ctx, path, args...), nil
}

// Register adds the wechatide tool and its bundled skill to server.
func (w *WeChatIDE) Register(server *mcp.Server) error {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "wechatide",
		Description: "Forward one wechatide call to the bridge host. Use it for project windows, login, preview/upload, compile, debug and cloud operations. Returns exitCode, stdout, stderr and durationMs; a non-zero exit code is reported as a tool error with the output preserved. Read the bundled wechatide skill with wechatide_skill before guessing tool names or flags.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in wechatideInput) (*mcp.CallToolResult, wechatideOutput, error) {
		out, err := w.Run(ctx, in)
		if err != nil {
			log.Printf("wechatide failed: tool=%q: %v", in.Tool, err)
			return nil, wechatideOutput{}, err
		}
		log.Printf("wechatide: client=%q tool=%q exitCode=%d durationMs=%d", in.Client, in.Tool, out.ExitCode, out.DurationMS)
		return &mcp.CallToolResult{IsError: out.ExitCode != 0}, out, nil
	})

	addSkillTool(server, wechatideSkill)
	return registerSkillResources(server, wechatideSkill)
}
