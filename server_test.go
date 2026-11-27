package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connectClient(t *testing.T, endpoint string) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func decodeState(t *testing.T, res *mcp.CallToolResult) WeChatCLIState {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	var state WeChatCLIState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("unmarshal structured content %s: %v", raw, err)
	}
	return state
}

func TestMCPToolsOverStreamableHTTP(t *testing.T) {
	port := freePort(t)
	project := t.TempDir()

	a := NewWeChatCLI(tempCLI(t), port, "host.docker.internal", 2*time.Second)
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

	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	session := connectClient(t, ts.URL+"/mcp")

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	if got := strings.Join(names, ","); got != "cli,cli_skill,wechatide,wechatide_bridge_skill,wechatide_skill" {
		t.Fatalf("tools = %s", got)
	}

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli",
		Arguments: map[string]any{"tool": "auto", "args": []any{"--project", project}},
	})
	if err != nil {
		t.Fatalf("cli auto: %v", err)
	}
	if res.IsError {
		t.Fatalf("cli auto returned error: %+v", res.Content)
	}
	state := decodeState(t, res)
	if !state.Open || !state.Launched || state.AlreadyOpen {
		t.Errorf("unexpected open state: %+v", state)
	}
	if state.Project != project {
		t.Errorf("project = %q, want %q", state.Project, project)
	}
	if want := "ws://host.docker.internal:" + strconv.Itoa(port); state.WSEndpoint != want {
		t.Errorf("wsEndpoint = %q, want %q", state.WSEndpoint, want)
	}

	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli",
		Arguments: map[string]any{"tool": "auto", "args": []any{"--project", project}},
	})
	if err != nil {
		t.Fatalf("second cli auto: %v", err)
	}
	if state := decodeState(t, res); !state.Open || !state.AlreadyOpen {
		t.Errorf("second cli auto not idempotent: %+v", state)
	}

	health, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("healthz: %v", err)
	}
	defer health.Body.Close()
	body, _ := io.ReadAll(health.Body)
	var healthBody map[string]any
	if err := json.Unmarshal(body, &healthBody); err != nil {
		t.Fatalf("healthz body %q: %v", body, err)
	}
	if healthBody["ok"] != true || healthBody["automationOpen"] != true {
		t.Errorf("healthz = %s", body)
	}
}

func TestMCPToolError(t *testing.T) {
	port := freePort(t)
	a := NewWeChatCLI(tempCLI(t), port, "host.docker.internal", time.Second)
	a.run = func(context.Context, []string) (string, error) {
		return "Error: not logged in", context.DeadlineExceeded
	}

	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	session := connectClient(t, ts.URL+"/mcp")
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli",
		Arguments: map[string]any{"tool": "auto", "args": []any{"--project", t.TempDir()}},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Fatal("cli auto succeeded, want tool error")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content type = %T", res.Content[0])
	}
	if !strings.Contains(text.Text, "not logged in") {
		t.Errorf("error text = %q", text.Text)
	}
}

func decodeOutput[T any](t *testing.T, res *mcp.CallToolResult) T {
	t.Helper()
	var out T
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal structured content %s: %v", raw, err)
	}
	return out
}

func TestMCPWeChatIDETool(t *testing.T) {
	a := NewWeChatCLI(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	w := NewWeChatIDE("wechatide", "test-client", time.Second)
	var got []string
	w.run = func(_ context.Context, args []string) (string, string, int, error) {
		got = append([]string(nil), args...)
		return `{"ok":true}`, "", 0, nil
	}
	handler, err := newHTTPHandler(a, w)
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	session := connectClient(t, ts.URL+"/mcp")

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "wechatide",
		Arguments: map[string]any{
			"tool": "check_wechatide_status",
			"args": []any{"--skill-version", "0.3.11"},
		},
	})
	if err != nil {
		t.Fatalf("wechatide: %v", err)
	}
	if res.IsError {
		t.Fatalf("wechatide returned error: %+v", res.Content)
	}
	out := decodeOutput[wechatideOutput](t, res)
	if out.ExitCode != 0 || out.Stdout != `{"ok":true}` {
		t.Errorf("unexpected output: %+v", out)
	}
	want := "-c test-client check_wechatide_status --skill-version 0.3.11"
	if joined := strings.Join(got, " "); joined != want {
		t.Errorf("args = %q, want %q", joined, want)
	}

	w.run = func(context.Context, []string) (string, string, int, error) {
		return "", "Error: upload rejected", 2, nil
	}
	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "wechatide",
		Arguments: map[string]any{"tool": "upload", "client": "Cursor"},
	})
	if err != nil {
		t.Fatalf("wechatide upload: %v", err)
	}
	if !res.IsError {
		t.Fatal("non-zero exit was not reported as a tool error")
	}
	failed := decodeOutput[wechatideOutput](t, res)
	if failed.ExitCode != 2 || failed.Stderr != "Error: upload rejected" {
		t.Errorf("unexpected failed output: %+v", failed)
	}
}

func TestMCPSkillResources(t *testing.T) {
	a := NewWeChatCLI(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	session := connectClient(t, ts.URL+"/mcp")

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "wechatide_skill"})
	if err != nil {
		t.Fatalf("wechatide_skill: %v", err)
	}
	list := decodeOutput[skillDocument](t, res)
	if len(list.Files) != 25 {
		t.Fatalf("files = %d, want 25: %v", len(list.Files), list.Files)
	}
	for _, want := range []string{"SKILL.md", "skills/automator/SKILL.md", "wechatide-tools/references/tools.yaml"} {
		if !containsString(list.Files, want) {
			t.Errorf("files missing %q", want)
		}
	}

	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "wechatide_skill",
		Arguments: map[string]any{"path": "SKILL.md"},
	})
	if err != nil {
		t.Fatalf("read SKILL.md: %v", err)
	}
	root := decodeOutput[skillDocument](t, res)
	if !strings.Contains(root.Content, "运行前门禁") {
		t.Errorf("root skill does not look like the upstream wechatide-skill: %q", root.Content[:200])
	}

	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "cli_skill"})
	if err != nil {
		t.Fatalf("cli_skill: %v", err)
	}
	cliList := decodeOutput[skillDocument](t, res)
	if len(cliList.Files) != 1 || cliList.Files[0] != "SKILL.md" {
		t.Fatalf("cli files = %v, want [SKILL.md]", cliList.Files)
	}

	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli_skill",
		Arguments: map[string]any{"path": "SKILL.md"},
	})
	if err != nil {
		t.Fatalf("read cli SKILL.md: %v", err)
	}
	cliRoot := decodeOutput[skillDocument](t, res)
	if !strings.Contains(cliRoot.Content, "--auto-port") {
		t.Error("cli skill does not document --auto-port")
	}

	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{Name: "wechatide_bridge_skill"})
	if err != nil {
		t.Fatalf("wechatide_bridge_skill: %v", err)
	}
	bridgeList := decodeOutput[skillDocument](t, res)
	if len(bridgeList.Files) != 1 || bridgeList.Files[0] != "SKILL.md" {
		t.Fatalf("bridge files = %v, want [SKILL.md]", bridgeList.Files)
	}
	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "wechatide_bridge_skill",
		Arguments: map[string]any{"path": "SKILL.md"},
	})
	if err != nil {
		t.Fatalf("read bridge SKILL.md: %v", err)
	}
	bridgeRoot := decodeOutput[skillDocument](t, res)
	if !strings.Contains(bridgeRoot.Content, "wechatide/SKILL.md") || !strings.Contains(bridgeRoot.Content, "cli/SKILL.md") {
		t.Error("bridge skill does not route to both sub-skills")
	}

	resources, err := session.ListResources(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	if len(resources.Resources) != 27 {
		t.Fatalf("resources = %d, want 27", len(resources.Resources))
	}
	cliURI := "cli://skill/SKILL.md"
	if !containsResource(resources.Resources, cliURI) {
		t.Fatalf("resource %q not listed", cliURI)
	}
	cliRead, err := session.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: cliURI})
	if err != nil {
		t.Fatalf("ReadResource %s: %v", cliURI, err)
	}
	if len(cliRead.Contents) != 1 || !strings.Contains(cliRead.Contents[0].Text, "--auto-port") {
		t.Errorf("unexpected cli resource contents: %+v", cliRead.Contents)
	}
	bridgeURI := "wechatide-bridge://skill/SKILL.md"
	if !containsResource(resources.Resources, bridgeURI) {
		t.Fatalf("resource %q not listed", bridgeURI)
	}
	uri := "wechatide://skill/skills/automator/SKILL.md"
	if !containsResource(resources.Resources, uri) {
		t.Fatalf("resource %q not listed", uri)
	}
	read, err := session.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if len(read.Contents) != 1 || !strings.Contains(read.Contents[0].Text, "automation_navigate") {
		t.Errorf("unexpected resource contents: %+v", read.Contents)
	}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func containsResource(items []*mcp.Resource, uri string) bool {
	for _, item := range items {
		if item.URI == uri {
			return true
		}
	}
	return false
}

func TestParseAutoArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		project string
		port    int
		extra   []string
		wantErr bool
	}{
		{name: "empty", wantErr: true},
		{name: "space form", args: []string{"--project", `C:\work\app`, "--auto-port", "9420"}, project: `C:\work\app`, port: 9420},
		{name: "equals form", args: []string{`--project=C:\work\app`, "--auto-port=9420"}, project: `C:\work\app`, port: 9420},
		{name: "project only", args: []string{"--project", `C:\work\app`}, project: `C:\work\app`},
		{name: "bad port", args: []string{"--project", `C:\work\app`, "--auto-port", "70000"}, wantErr: true},
		{name: "missing project value", args: []string{"--project"}, wantErr: true},
		{name: "reject trust project", args: []string{"--project", `C:\work\app`, "--trust-project"}, wantErr: true},
		{name: "extra flags", args: []string{"--project", `C:\work\app`, "--auto-account", "touristappid"}, project: `C:\work\app`, extra: []string{"--auto-account", "touristappid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project, port, extra, err := parseAutoArgs(tt.args)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if project != tt.project || port != tt.port || strings.Join(extra, ",") != strings.Join(tt.extra, ",") {
				t.Errorf("got project=%q port=%d extra=%v, want project=%q port=%d extra=%v", project, port, extra, tt.project, tt.port, tt.extra)
			}
		})
	}
}

func TestMCPCLIPassesSubcommandThrough(t *testing.T) {
	a := NewWeChatCLI(tempCLI(t), freePort(t), "host.docker.internal", 2*time.Second)
	var got []string
	a.runRaw = func(_ context.Context, args []string) (string, string, int, error) {
		got = args
		return "ok from cli", "", 0, nil
	}
	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	session := connectClient(t, ts.URL+"/mcp")

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli",
		Arguments: map[string]any{"tool": "close", "args": []any{"--project", `C:\work\app`}},
	})
	if err != nil {
		t.Fatalf("cli close: %v", err)
	}
	if res.IsError {
		t.Fatalf("cli close returned error: %+v", res.Content)
	}
	out := decodeOutput[cliOutput](t, res)
	if out.ExitCode != 0 || out.Stdout != "ok from cli" {
		t.Errorf("output = %+v", out)
	}
	if want := []string{"close", "--project", `C:\work\app`}; !equalStrings(got, want) {
		t.Errorf("argv = %q, want %q", got, want)
	}

	a.runRaw = func(_ context.Context, args []string) (string, string, int, error) {
		return "", "boom", 2, nil
	}
	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli",
		Arguments: map[string]any{"tool": "upload", "args": []any{"--project", `C:\work\app`}},
	})
	if err != nil {
		t.Fatalf("cli upload: %v", err)
	}
	if !res.IsError {
		t.Fatal("non-zero CLI exit should be a tool error")
	}
	out = decodeOutput[cliOutput](t, res)
	if out.ExitCode != 2 || out.Stderr != "boom" {
		t.Errorf("output = %+v", out)
	}
}

func TestMCPAutoDerivesAdvertisedHostFromRequest(t *testing.T) {
	port := freePort(t)
	project := t.TempDir()
	a := NewWeChatCLI(tempCLI(t), port, "", 2*time.Second)
	listeners := make(chan net.Listener, 1)
	a.run = func(context.Context, []string) (string, error) {
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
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

	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	session := connectClient(t, ts.URL+"/mcp")
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli",
		Arguments: map[string]any{"tool": "auto", "args": []any{"--project", project}},
	})
	if err != nil {
		t.Fatalf("cli auto: %v", err)
	}
	if res.IsError {
		t.Fatalf("cli auto returned error: %+v", res.Content)
	}
	state := decodeState(t, res)
	if want := "ws://127.0.0.1:" + strconv.Itoa(port); state.WSEndpoint != want {
		t.Fatalf("wsEndpoint = %q, want %q", state.WSEndpoint, want)
	}
}

func TestMCPCLIRejectsTrustProject(t *testing.T) {
	a := NewWeChatCLI(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	a.run = func(context.Context, []string) (string, error) {
		t.Fatal("--trust-project must be rejected before the CLI runs")
		return "", nil
	}
	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	session := connectClient(t, ts.URL+"/mcp")

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli",
		Arguments: map[string]any{"tool": "auto", "args": []any{"--project", t.TempDir(), "--trust-project"}},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Fatal("--trust-project should be a tool error")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(text.Text, "--trust-project is not allowed") {
		t.Fatalf("unexpected error content: %+v", res.Content)
	}
}

func TestMCPCLIRejectsUnsupportedCommand(t *testing.T) {
	a := NewWeChatCLI(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	a.runRaw = func(context.Context, []string) (string, string, int, error) {
		t.Fatal("RunCommand should reject unsupported commands before running the CLI")
		return "", "", 0, nil
	}
	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	session := connectClient(t, ts.URL+"/mcp")

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "cli",
		Arguments: map[string]any{"tool": "deploy", "args": []any{}},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Fatal("unsupported cli command should be a tool error")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(text.Text, "unsupported cli command") {
		t.Fatalf("unexpected error content: %+v", res.Content)
	}
}
