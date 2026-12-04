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
	if len(files) != 25 {
		t.Fatalf("files = %d, want 25", len(files))
	}
	for _, want := range []string{
		"SKILL.md",
		"wechatide/skill.yaml",
		"wechatide/references/tool-index.md",
		"wechatide/references/tool-index.md",
		"wechatide/skills/automator/SKILL.md",
		"wechatide/skills/installer/scripts/check-installation.mjs",
		"wechatide/wechatide-tools/references/tools.yaml",
	} {
		if !containsString(files, want) {
			t.Errorf("missing %q", want)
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
	data, err := webridgeSkill.read(`wechatide\skills\automator\SKILL.md`)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "automation_navigate") {
		t.Error("automator reference does not contain the upstream automation tools")
	}
}

func TestRootSkillIsTheWebridgeEntry(t *testing.T) {
	data, err := webridgeSkill.read("SKILL.md")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "name: webridge") {
		t.Error("root skill is not named webridge")
	}
	for _, want := range []string{"automator 与 sync_*", "业务功能", "webridge automator"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("root skill does not document %q", want)
		}
	}
}

func TestCLIReferenceUsesWebridgeCommands(t *testing.T) {
	data, err := webridgeSkill.read("SKILL.md")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	for _, want := range []string{"webridge automator", "--auto-port", "sync_upload"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("cli reference does not document %q", want)
		}
	}
}
