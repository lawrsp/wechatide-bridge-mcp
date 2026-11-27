package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverVersion = "0.2.0"

const serverInstructions = `wechatide-bridge is an MCP forwarding server. It runs on a host where the WeChat DevTools CLIs are installed and forwards each call from a client (Docker/WSL container or another machine) to that host.

It exposes two independent forwarders:

- cli: forwards one WeChat DevTools native CLI call. tool is the subcommand (auto, open, close, login, preview, upload, quit) and args are the original CLI arguments. tool=auto is special: it opens the automation port, waits until it is reachable, and returns open/port/project/wsEndpoint for miniprogram-automator connect(). Other subcommands return exitCode/stdout/stderr; a non-zero exit is a tool error. If the automator closes the service, call cli auto again. One IDE instance automates one project at a time.
- wechatide: forwards one wechatide call to the bridge host (client + tool + args); use it for project windows, login, preview/upload, compile, debug and cloud operations.

The skill entry point is wechatide_bridge_skill (wechatide-bridge://skill/SKILL.md): it explains routing. cli_skill (cli://skill/<path>) and wechatide_skill (wechatide://skill/<path>) expose the bundled reference docs; each tool lists its own files when path is omitted.`

// advertiseHostKey carries the host the MCP client used to reach this bridge,
// so cli auto can return a wsEndpoint the client can actually connect to.
type advertiseHostKey struct{}

func advertiseHostFromContext(ctx context.Context) string {
	host, _ := ctx.Value(advertiseHostKey{}).(string)
	return host
}

func withAdvertiseHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		ctx := context.WithValue(r.Context(), advertiseHostKey{}, host)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func newMCPServer(c *WeChatCLI, w *WeChatIDE) (*mcp.Server, error) {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "wechatide-bridge-mcp",
		Version: serverVersion,
	}, &mcp.ServerOptions{Instructions: serverInstructions})

	if err := c.Register(server); err != nil {
		return nil, err
	}
	if err := w.Register(server); err != nil {
		return nil, err
	}
	addSkillTool(server, bridgeSkill)
	if err := registerSkillResources(server, bridgeSkill); err != nil {
		return nil, err
	}
	return server, nil
}

// newHTTPHandler serves the MCP streamable HTTP endpoint and a small health
// endpoint used to verify connectivity from Docker or another machine.
func newHTTPHandler(c *WeChatCLI, w *WeChatIDE) (http.Handler, error) {
	server, err := newMCPServer(c, w)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
	mux.Handle("/mcp", withAdvertiseHost(mcpHandler))
	mux.HandleFunc("/healthz", func(rw http.ResponseWriter, _ *http.Request) {
		state := c.Status()
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]any{
			"ok":             true,
			"autoPort":       state.Port,
			"automationOpen": state.Open,
		})
	})
	return mux, nil
}
