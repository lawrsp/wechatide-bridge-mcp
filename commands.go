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

// nativeCLICommands are the WeChat DevTools CLI subcommands exposed as
// sync_<name>. They are prefixed so they can share one namespace with the
// wechatide tools without ambiguity.
var nativeCLICommands = []string{"auto", "open", "close", "login", "preview", "upload", "quit"}

var wechatideToolName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// commandOptions are the options webridge handles itself; every other
// argument is forwarded to the host CLI unchanged.
type commandOptions struct {
	Client  string
	Token   string
	Timeout int
}

func runNativeCLI(server, tool string, args []string) int {
	if !containsCommand(nativeCLICommands, tool) {
		return printError(fmt.Errorf("unknown command %q; supported: automator, sync_%s", "sync_"+tool, strings.Join(nativeCLICommands, ", sync_")))
	}
	rest, opts, err := splitOptions(args)
	if err != nil {
		return printError(err)
	}
	if opts.Client != "" || opts.Token != "" {
		return printError(fmt.Errorf("sync_%s does not accept --client or --token", tool))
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

func containsCommand(commands []string, want string) bool {
	for _, command := range commands {
		if command == want {
			return true
		}
	}
	return false
}

func usage() {
	fmt.Fprint(os.Stderr, `webridge <command> [args...] [options...]

Commands
  automator
        Open or reuse the automation port for miniprogram-automator.
  sync_open, sync_close, sync_login, sync_preview, sync_upload, sync_quit
        Synchronous project window, login, preview, upload and quit operations.
  <function>
        Any business function name, e.g. check_wechatide_status, open_project_window,
        login, upload, automation_navigate. See "webridge skill read wechatide/references/tool-index.md".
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
  webridge upload --project "C:\work\app" --upload-version 1.0.0 --desc "build 42"
  webridge skill read wechatide/references/tool-index.md
  webridge --server http://192.168.1.10:8787/mcp health
`)
}
