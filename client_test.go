package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func captureOutput(t *testing.T, fn func() int) (stdout, stderr string, code int) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout, os.Stderr = outW, errW
	code = fn()
	_ = outW.Close()
	_ = errW.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	out, _ := io.ReadAll(outR)
	errOut, _ := io.ReadAll(errR)
	_ = outR.Close()
	_ = errR.Close()
	return string(out), string(errOut), code
}

func TestSplitOptions(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		rest  []string
		opts  commandOptions
		error bool
	}{
		{
			name: "options anywhere",
			args: []string{"--project", `C:\work\app`, "--client", "Cursor", "--timeout", "60", "--token", "abc"},
			rest: []string{"--project", `C:\work\app`},
			opts: commandOptions{Client: "Cursor", Token: "abc", Timeout: 60},
		},
		{
			name: "equals form",
			args: []string{"--client=Cursor", "--timeout=30", "--project", "x"},
			rest: []string{"--project", "x"},
			opts: commandOptions{Client: "Cursor", Timeout: 30},
		},
		{
			name: "terminator stops parsing",
			args: []string{"--project", "x", "--", "--client", "not-an-option"},
			rest: []string{"--project", "x", "--client", "not-an-option"},
		},
		{
			name:  "missing value",
			args:  []string{"--client"},
			error: true,
		},
		{
			name:  "timeout out of range",
			args:  []string{"--timeout", "601"},
			error: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rest, opts, err := splitOptions(tt.args)
			if (err != nil) != tt.error {
				t.Fatalf("err = %v, want error %v", err, tt.error)
			}
			if tt.error {
				return
			}
			if strings.Join(rest, "\x00") != strings.Join(tt.rest, "\x00") {
				t.Errorf("rest = %q, want %q", rest, tt.rest)
			}
			if opts != tt.opts {
				t.Errorf("opts = %+v, want %+v", opts, tt.opts)
			}
		})
	}
}

func TestWebridgeCLIAutoEndToEnd(t *testing.T) {
	port := freePort(t)
	project := t.TempDir()
	cli := NewWeChatCLI(tempCLI(t), port, "", 2*time.Second)
	listeners := make(chan net.Listener, 1)
	t.Cleanup(func() {
		select {
		case l := <-listeners:
			l.Close()
		default:
		}
	})
	cli.run = func(context.Context, []string) (string, error) {
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return "", err
		}
		listeners <- l
		return "", nil
	}

	handler, err := newHTTPHandler(cli, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	stdout, stderr, code := captureOutput(t, func() int {
		return runAutomator(ts.URL+"/mcp", []string{"--project", project})
	})
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	var state WeChatCLIState
	if err := json.Unmarshal([]byte(stdout), &state); err != nil {
		t.Fatalf("decode stdout %q: %v", stdout, err)
	}
	if !state.Open || state.Port != port {
		t.Errorf("state = %+v", state)
	}
	if want := "ws://127.0.0.1:" + strconv.Itoa(port); state.WSEndpoint != want {
		t.Errorf("wsEndpoint = %q, want %q", state.WSEndpoint, want)
	}
}

func TestAutomatorHelp(t *testing.T) {
	_, stderr, code := captureOutput(t, func() int {
		return runAutomator("", []string{"--help"})
	})
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	for _, want := range []string{"webridge automator --project", "--auto-port", "--trust-project"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("automator help does not contain %q:\n%s", want, stderr)
		}
	}
}

func TestWebridgeWeChatIDELoginRoutesToWechatide(t *testing.T) {
	cli := NewWeChatCLI(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	ide := NewWeChatIDE("wechatide", "test-client", time.Second)
	var got []string
	ide.run = func(_ context.Context, args []string) (string, string, int, error) {
		got = append([]string(nil), args...)
		return `{"ok":true}`, "", 0, nil
	}
	handler, err := newHTTPHandler(cli, ide)
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	stdout, stderr, code := captureOutput(t, func() int {
		return runWeChatIDE(ts.URL+"/mcp", "login", []string{"--type", "image"})
	})
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	if want := "-c test-client login --type image"; strings.Join(got, " ") != want {
		t.Errorf("args = %q, want %q", strings.Join(got, " "), want)
	}
	if !strings.Contains(stdout, `"stdout": "{\"ok\":true}"`) {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestWebridgeSkillListAndRead(t *testing.T) {
	cli := NewWeChatCLI(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	handler, err := newHTTPHandler(cli, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	stdout, stderr, code := captureOutput(t, func() int {
		return runSkill(ts.URL+"/mcp", []string{"list"})
	})
	if code != 0 {
		t.Fatalf("skill list exit = %d, stderr = %s", code, stderr)
	}
	var files []string
	if err := json.Unmarshal([]byte(stdout), &files); err != nil {
		t.Fatalf("decode files %q: %v", stdout, err)
	}
	if len(files) != 19 {
		t.Fatalf("files = %d, want 19", len(files))
	}
	if !containsString(files, "references/command-index.md") {
		t.Errorf("files missing references/command-index.md")
	}

	stdout, stderr, code = captureOutput(t, func() int {
		return runSkill(ts.URL+"/mcp", []string{"read", "SKILL.md"})
	})
	if code != 0 {
		t.Fatalf("skill read exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "技能地图") {
		t.Errorf("root skill is not the overview: %q", stdout[:120])
	}
}

func TestWebridgeHealth(t *testing.T) {
	cli := NewWeChatCLI(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	handler, err := newHTTPHandler(cli, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	stdout, stderr, code := captureOutput(t, func() int {
		return runHealth(ts.URL+"/mcp", nil)
	})
	if code != 0 {
		t.Fatalf("health exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, `"ok": true`) {
		t.Errorf("health output = %q", stdout)
	}
}

func TestWebridgeUnknownCommandIsRejected(t *testing.T) {
	_, stderr, code := captureOutput(t, func() int {
		return runWeChatIDE("http://127.0.0.1:1/mcp", "../etc/passwd", nil)
	})
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr, `"error"`) {
		t.Errorf("stderr = %q", stderr)
	}
}
