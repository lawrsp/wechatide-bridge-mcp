package main

import (
	"strings"
	"testing"
)

func TestWebridgeSkillFiles(t *testing.T) {
	files, err := webridgeSkill.files()
	if err != nil {
		t.Fatalf("files: %v", err)
	}
	if len(files) != 19 {
		t.Fatalf("files = %d, want 19", len(files))
	}
	for _, want := range []string{
		"SKILL.md",
		"references/command-index.md",
		"references/environment-readiness.md",
		"references/tools.yaml",
		"initializer/SKILL.md",
		"automator/SKILL.md",
		"previewer/SKILL.md",
		"project-manager/references/create-project-guide.md",
	} {
		if !containsString(files, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, unexpected := range []string{
		"wechatide/skills/automator/SKILL.md",
		"wechatide/references/tool-index.md",
		"wechatide/wechatide-tools/references/tools.yaml",
		"skills/installer/SKILL.md",
		"installer/SKILL.md",
		"installer/scripts/check-installation.mjs",
		"skill.yaml",
	} {
		if containsString(files, unexpected) {
			t.Errorf("unexpected skill path %q", unexpected)
		}
	}
}

func TestReadSkillFileRejectsTraversal(t *testing.T) {
	for _, p := range []string{"../SKILL.md", "../../etc/passwd", "/etc/passwd", `..\SKILL.md`, ".", ""} {
		if _, err := webridgeSkill.read(p); err == nil {
			t.Errorf("read(%q) succeeded, want error", p)
		}
	}
}

func TestReadSkillFileAcceptsWindowsSeparators(t *testing.T) {
	data, err := webridgeSkill.read(`automator\SKILL.md`)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "automation_navigate") {
		t.Error("automator skill does not contain the automation commands")
	}
}

func TestRootSkillIsTheOverviewWithoutCommands(t *testing.T) {
	data, err := webridgeSkill.read("SKILL.md")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	root := string(data)
	if !strings.Contains(root, "name: webridge") {
		t.Error("root skill is not named webridge")
	}
	for _, want := range []string{"技能地图", "initializer/", "references/command-index.md", "跨技能移交"} {
		if !strings.Contains(root, want) {
			t.Errorf("root skill does not contain %q", want)
		}
	}
	for _, unwanted := range []string{"webridge automator", "webridge upload", "sync_open", "```"} {
		if strings.Contains(root, unwanted) {
			t.Errorf("root skill should not contain concrete command text %q", unwanted)
		}
	}
}

func TestFunctionalSkillsDocumentCommands(t *testing.T) {
	cases := []struct {
		path string
		want []string
	}{
		{"initializer/SKILL.md", []string{"webridge check_wechatide_status", "webridge login", "webridge open_project_window", "webridge sync_login", "webridge sync_open", "webridge sync_close", "webridge sync_quit"}},
		{"automator/SKILL.md", []string{"webridge automator", "--auto-port", "webridge automation_game_action"}},
		{"previewer/SKILL.md", []string{"webridge auto_preview", "webridge upload", "webridge sync_preview", "webridge sync_upload"}},
		{"compiler/SKILL.md", []string{"webridge simulator_refresh", "webridge build_npm"}},
		{"debugger/SKILL.md", []string{"webridge get_simulator_console", "webridge simulator_screenshot"}},
		{"cloudbase-operator/SKILL.md", []string{"webridge cloud_fn_deploy", "webridge cloud_db_read_doc"}},
	}
	for _, tc := range cases {
		data, err := webridgeSkill.read(tc.path)
		if err != nil {
			t.Fatalf("read %s: %v", tc.path, err)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s does not document %q", tc.path, want)
			}
		}
	}
}
