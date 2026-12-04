package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverVersion = "0.3.2"

const serverInstructions = `webridge is an MCP forwarding server. It runs on a host where WeChat DevTools is installed and forwards each call from a client (Docker/WSL container or another machine) to that host.

The MCP endpoint exposes three tools:

- cli: forwards one native WeChat DevTools CLI call (auto, open, close, login, preview, upload, quit). tool=auto is special: it opens the automation port, waits until it is reachable, and returns open/port/project/wsEndpoint for miniprogram-automator connect().
- wechatide: forwards one wechatide call (client + tool + args) for project windows, login, preview/upload, compile, debug and cloud operations.
- webridge_skill: lists or reads the bundled skill. The same files are exposed as webridge://skill/<path> resources.

The same binary is the command-line client. The CLI presents one unified command surface over both forwarders; the bundled skill is organized as one overview (SKILL.md) plus functional skills (initializer, project-manager, project-config, compiler, previewer, automator, debugger, cloudbase-operator) and shared references. Read the overview first; it routes each intent to exactly one functional skill. A pending+taskId result means the action is not finished: poll only login/auth tasks, otherwise remind the user and keep the task context.`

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
		Name:    "webridge",
		Version: serverVersion,
	}, &mcp.ServerOptions{Instructions: serverInstructions})

	if err := c.Register(server); err != nil {
		return nil, err
	}
	if err := w.Register(server); err != nil {
		return nil, err
	}
	addSkillTool(server, webridgeSkill)
	if err := registerSkillResources(server, webridgeSkill); err != nil {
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
