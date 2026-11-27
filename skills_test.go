package main

import (
	"strings"
	"testing"
)

func TestSkillFilesMatchSourceTree(t *testing.T) {
	files, err := skillFiles()
	if err != nil {
		t.Fatalf("skillFiles: %v", err)
	}
	if len(files) != 25 {
		t.Fatalf("files = %d, want 25", len(files))
	}
	for _, want := range []string{
		"SKILL.md",
		"skill.yaml",
		"skills/automator/SKILL.md",
		"skills/installer/scripts/check-installation.mjs",
		"references/tool-index.md",
		"wechatide-tools/references/tools.yaml",
	} {
		if !containsString(files, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestReadSkillFileRejectsTraversal(t *testing.T) {
	for _, p := range []string{"../SKILL.md", "../../etc/passwd", "/etc/passwd", `..\SKILL.md`, ".", ""} {
		if _, err := readSkillFile(p); err == nil {
			t.Errorf("readSkillFile(%q) succeeded, want error", p)
		}
	}
}

func TestReadSkillFileAcceptsWindowsSeparators(t *testing.T) {
	data, err := readSkillFile(`skills\automator\SKILL.md`)
	if err != nil {
		t.Fatalf("readSkillFile: %v", err)
	}
	if !strings.Contains(string(data), "bridge 环境") {
		t.Error("automator skill does not contain the bridge note")
	}
}
