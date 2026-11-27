package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestWeChatIDERunBuildsArgs(t *testing.T) {
	w := NewWeChatIDE("wechatide", "default-client", time.Second)
	var got []string
	w.run = func(_ context.Context, args []string) (string, string, int, error) {
		got = append([]string(nil), args...)
		return `{"ok":true}`, "", 0, nil
	}

	out, err := w.Run(context.Background(), wechatideInput{
		Client: "Cursor",
		Tool:   "open_project_window",
		Args:   []string{"--project", `C:\work\my app`},
		Token:  "secret",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.ExitCode != 0 || out.Stdout != `{"ok":true}` {
		t.Errorf("unexpected output: %+v", out)
	}
	want := `-c Cursor open_project_window --project C:\work\my app --token=secret`
	if joined := strings.Join(got, " "); joined != want {
		t.Errorf("args = %q, want %q", joined, want)
	}
}

func TestWeChatIDEUsesDefaultClient(t *testing.T) {
	w := NewWeChatIDE("wechatide", "bridge-client", time.Second)
	var got []string
	w.run = func(_ context.Context, args []string) (string, string, int, error) {
		got = append([]string(nil), args...)
		return "", "", 0, nil
	}
	if _, err := w.Run(context.Background(), wechatideInput{Tool: "project_list"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got[1] != "bridge-client" {
		t.Errorf("client = %q, want bridge-client", got[1])
	}
}

func TestWeChatIDENonZeroExitIsData(t *testing.T) {
	w := NewWeChatIDE("wechatide", "test-client", time.Second)
	w.run = func(context.Context, []string) (string, string, int, error) {
		return "", "Error: not logged in", 3, nil
	}
	out, err := w.Run(context.Background(), wechatideInput{Tool: "upload"})
	if err != nil {
		t.Fatalf("Run returned error for non-zero exit: %v", err)
	}
	if out.ExitCode != 3 || out.Stderr != "Error: not logged in" {
		t.Errorf("unexpected output: %+v", out)
	}
}

func TestWeChatIDETimeout(t *testing.T) {
	w := NewWeChatIDE("wechatide", "test-client", 20*time.Millisecond)
	w.run = func(ctx context.Context, _ []string) (string, string, int, error) {
		<-ctx.Done()
		return "", "still running", -1, nil
	}
	_, err := w.Run(context.Background(), wechatideInput{Tool: "upload"})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout", err)
	}
}

func TestWeChatIDEStartError(t *testing.T) {
	w := NewWeChatIDE("/nonexistent/wechatide-for-test", "test-client", time.Second)
	_, err := w.Run(context.Background(), wechatideInput{Tool: "project_list"})
	if err == nil {
		t.Fatal("Run succeeded, want start error")
	}
	if !strings.Contains(err.Error(), "failed to run wechatide") {
		t.Errorf("err = %v", err)
	}
}

func TestWeChatIDETruncatesOutput(t *testing.T) {
	w := NewWeChatIDE("wechatide", "test-client", time.Second)
	w.run = func(context.Context, []string) (string, string, int, error) {
		return strings.Repeat("a", maxWeChatIDEOutput+100), "", 0, nil
	}
	out, err := w.Run(context.Background(), wechatideInput{Tool: "project_list"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !out.Truncated || len(out.Stdout) >= maxWeChatIDEOutput+100 {
		t.Errorf("output was not truncated: len=%d truncated=%v", len(out.Stdout), out.Truncated)
	}
}

func TestWeChatIDEInputValidation(t *testing.T) {
	tests := []struct {
		name    string
		wechat  *WeChatIDE
		input   wechatideInput
		wantErr string
	}{
		{
			name:    "missing client",
			wechat:  &WeChatIDE{Path: "wechatide", Timeout: time.Second},
			input:   wechatideInput{Tool: "project_list"},
			wantErr: "client is required",
		},
		{
			name:    "missing tool",
			wechat:  NewWeChatIDE("wechatide", "test-client", time.Second),
			input:   wechatideInput{},
			wantErr: "invalid tool name",
		},
		{
			name:    "flag as tool",
			wechat:  NewWeChatIDE("wechatide", "test-client", time.Second),
			input:   wechatideInput{Tool: "--token"},
			wantErr: "invalid tool name",
		},
		{
			name:    "token in args",
			wechat:  NewWeChatIDE("wechatide", "test-client", time.Second),
			input:   wechatideInput{Tool: "project_list", Args: []string{"--token", "secret"}},
			wantErr: "token field",
		},
		{
			name:    "timeout too large",
			wechat:  NewWeChatIDE("wechatide", "test-client", time.Second),
			input:   wechatideInput{Tool: "project_list", TimeoutSeconds: 601},
			wantErr: "between 0 and 600",
		},
		{
			name:    "missing cli path",
			wechat:  &WeChatIDE{DefaultClient: "test-client", Timeout: time.Second},
			input:   wechatideInput{Tool: "project_list"},
			wantErr: "not configured",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.wechat.Run(context.Background(), tt.input)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestWeChatIDEParentCancel(t *testing.T) {
	w := NewWeChatIDE("wechatide", "test-client", time.Hour)
	w.run = func(ctx context.Context, _ []string) (string, string, int, error) {
		<-ctx.Done()
		return "", "", -1, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := w.Run(ctx, wechatideInput{Tool: "project_list"})
	if err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("err = %v, want cancellation", err)
	}
}

func TestWeChatIDETimeoutOverride(t *testing.T) {
	w := NewWeChatIDE("wechatide", "test-client", time.Hour)
	w.run = func(ctx context.Context, _ []string) (string, string, int, error) {
		<-ctx.Done()
		return "", "", -1, nil
	}
	start := time.Now()
	_, err := w.Run(context.Background(), wechatideInput{Tool: "project_list", TimeoutSeconds: 1})
	if err == nil {
		t.Fatal("want timeout")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("timeout override ignored, waited %s", elapsed)
	}
}
