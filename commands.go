package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var wechatideToolName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// commandOptions are the options webridge handles itself; every other
// argument is forwarded to the host unchanged.
type commandOptions struct {
	Client  string
	Token   string
	Timeout int
}

// runNativeCLI forwards one native DevTools CLI subcommand. The sync_open,
// sync_close, sync_login, sync_preview, sync_upload and sync_quit commands in
// main each dispatch to one explicit subcommand.
func runNativeCLI(server, tool string, args []string) int {
	rest, opts, err := splitOptions(args)
	if err != nil {
		return printError(err)
	}
	if opts.Client != "" || opts.Token != "" {
		return printError(errors.New("this command does not accept --client or --token"))
	}

	arguments := map[string]any{"tool": tool, "args": rest}
	if opts.Timeout > 0 {
		arguments["timeoutSeconds"] = opts.Timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout(opts.Timeout))
	defer cancel()

	res, err := callTool(ctx, resolveServer(server), "cli", arguments)
	if err != nil {
		return printError(err)
	}
	return renderResult(res)
}

// runAutomator opens or reuses the automation port through the native CLI
// forwarder.
func runAutomator(server string, args []string) int {
	if helpRequested(args) {
		automatorUsage()
		return 0
	}
	rest, opts, err := splitOptions(args)
	if err != nil {
		return printError(err)
	}
	if opts.Client != "" || opts.Token != "" {
		return printError(errors.New("automator does not accept --client or --token"))
	}

	arguments := map[string]any{"tool": "auto", "args": rest}
	if opts.Timeout > 0 {
		arguments["timeoutSeconds"] = opts.Timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout(opts.Timeout))
	defer cancel()

	res, err := callTool(ctx, resolveServer(server), "cli", arguments)
	if err != nil {
		return printError(err)
	}
	return renderResult(res)
}

func runWeChatIDE(server, tool string, args []string) int {
	if !wechatideToolName.MatchString(tool) {
		return printError(fmt.Errorf("unknown command %q; run \"webridge help\" or read the webridge skill", tool))
	}
	rest, opts, err := splitOptions(args)
	if err != nil {
		return printError(err)
	}

	arguments := map[string]any{"tool": tool, "args": rest}
	if opts.Client != "" {
		arguments["client"] = opts.Client
	}
	if opts.Token != "" {
		arguments["token"] = opts.Token
	}
	if opts.Timeout > 0 {
		arguments["timeoutSeconds"] = opts.Timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout(opts.Timeout))
	defer cancel()

	res, err := callTool(ctx, resolveServer(server), "wechatide", arguments)
	if err != nil {
		return printError(err)
	}
	return renderResult(res)
}

func runSkill(server string, args []string) int {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout(0))
	defer cancel()
	endpoint := resolveServer(server)

	switch sub {
	case "list":
		if len(args) != 0 {
			return printError(errors.New("usage: webridge skill list"))
		}
		res, err := callTool(ctx, endpoint, "webridge_skill", map[string]any{})
		if err != nil {
			return printError(err)
		}
		if res.IsError {
			fmt.Fprintln(os.Stderr, firstText(res))
			return 1
		}
		var doc skillDocument
		if err := decodeStructured(res, &doc); err != nil {
			return printError(err)
		}
		out, err := json.MarshalIndent(doc.Files, "", "  ")
		if err != nil {
			return printError(err)
		}
		fmt.Println(string(out))
		return 0
	case "read":
		if len(args) != 1 {
			return printError(errors.New("usage: webridge skill read <path>"))
		}
		res, err := callTool(ctx, endpoint, "webridge_skill", map[string]any{"path": args[0]})
		if err != nil {
			return printError(err)
		}
		if res.IsError {
			fmt.Fprintln(os.Stderr, firstText(res))
			return 1
		}
		var doc skillDocument
		if err := decodeStructured(res, &doc); err != nil {
			return printError(err)
		}
		fmt.Print(doc.Content)
		if !strings.HasSuffix(doc.Content, "\n") {
			fmt.Println()
		}
		return 0
	default:
		return printError(fmt.Errorf("unknown skill subcommand %q; use list or read", sub))
	}
}

func runHealth(server string, args []string) int {
	if len(args) != 0 {
		return printError(errors.New("usage: webridge health"))
	}
	endpoint := resolveServer(server)
	u, err := url.Parse(endpoint)
	if err != nil {
		return printError(fmt.Errorf("invalid server URL %q: %w", endpoint, err))
	}
	u.Path = "/healthz"
	u.RawQuery = ""
	u.Fragment = ""

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return printError(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return printError(fmt.Errorf("check %s: %w", u, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return printError(err)
	}

	var payload any
	if err := json.Unmarshal(body, &payload); err == nil {
		out, marshalErr := json.MarshalIndent(payload, "", "  ")
		if marshalErr == nil {
			fmt.Println(string(out))
		} else {
			fmt.Print(string(body))
		}
	} else {
		fmt.Print(string(body))
	}
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

// splitOptions extracts webridge's own options wherever they appear before a
// "--" terminator. The remaining arguments are forwarded verbatim.
func splitOptions(args []string) ([]string, commandOptions, error) {
	var opts commandOptions
	rest := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		name, value, hasValue := strings.Cut(arg, "=")
		switch name {
		case "--client", "--token", "--timeout":
			if !hasValue {
				if i+1 >= len(args) {
					return nil, opts, fmt.Errorf("%s requires a value", name)
				}
				i++
				value = args[i]
			}
			switch name {
			case "--client":
				opts.Client = value
			case "--token":
				opts.Token = value
			case "--timeout":
				n, err := strconv.Atoi(value)
				if err != nil || n < 1 || n > 600 {
					return nil, opts, errors.New("--timeout must be between 1 and 600 seconds")
				}
				opts.Timeout = n
			}
		default:
			rest = append(rest, arg)
		}
	}
	return rest, opts, nil
}

func decodeStructured(res *mcp.CallToolResult, v any) error {
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return fmt.Errorf("encode result: %w", err)
	}
	return json.Unmarshal(raw, v)
}

// helpRequested reports whether args ask for help before a "--" terminator.
// The automator command is handled locally because the native CLI auto
// subcommand requires --project before it would show its own help.
func helpRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	return false
}

func automatorUsage() {
	fmt.Fprint(os.Stderr, `webridge automator --project <host-path> [--auto-port <port>] [--auto-account <account>]

Open or reuse the automation port for miniprogram-automator on the bridge host.

  --project      host-visible absolute path of the project (required)
  --auto-port    automation port; defaults to the server's -auto-port (9420)
  --auto-account account used by the automation session

--trust-project is rejected. The command waits until the port is reachable and
returns open, port, project, wsEndpoint, alreadyOpen, launched and elapsedMs.
`)
}

func usage() {
	fmt.Fprint(os.Stderr, `webridge <command> [args...] [options...]

One unified command surface; every command forwards one call to the bridge host.
The bundled functional skills document when and how to use each command.

Commands
  automator
        Open or reuse the automation port for miniprogram-automator.
  check_wechatide_status, login, sync_login, auth,
  open_project_window, sync_open, close_project_window, sync_close, quit, sync_quit,
  get_user_appids, automation_runtime_info, polling_task_result
        Session, login, project window and runtime context.
  project_list, project_import, project_remove, share_minicode, import_minicode
        Project list and code snippets.
  auto_preview, sync_preview, create_preview_qrcode, upload, sync_upload
        Preview and release.
  simulator_open_page, simulator_refresh, compile_wxml, compile_wxss, build_npm
        Compilation and simulator refresh.
  automation_*, simulator_screenshot, get_simulator_*, automation_wx_api,
  debug_clear_cache
        Automation and debugging.
  cloud_*
        Cloud development.
  serve     run the bridge server on this host.
  skill     list or read the bundled skill: skill list | skill read <path>.
  health    check the bridge server.
  version   print the webridge version.
  help      this help.

Global options (before the command)
  --server URL   MCP endpoint; default http://127.0.0.1:8787/mcp, env WEBRIDGE_SERVER

Forwarded options (anywhere before --)
  --client NAME  client name used by business functions; defaults to the server setting
  --token TOKEN  access token, only when the host enables tokens
  --timeout N    timeout in seconds (1-600); default 300

Examples
  webridge automator --project "C:\work\app"
  webridge check_wechatide_status --skill-version 0.3.11
  webridge open_project_window --project "C:\work\app"
  webridge upload --project "C:\work\app" --upload-version 1.0.0 --desc "build 42"
  webridge skill read references/command-index.md
  webridge --server http://192.168.1.10:8787/mcp health
`)
}
