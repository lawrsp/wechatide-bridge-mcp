package main

import (
	"strings"
	"testing"
)

func TestSkillGroupFiles(t *testing.T) {
	cases := []struct {
		name  string
		group skillGroup
		want  int
		paths []string
	}{
		{
			name:  "wechatide",
			group: wechatideSkill,
			want:  25,
			paths: []string{
				"SKILL.md",
				"skill.yaml",
				"skills/automator/SKILL.md",
				"skills/installer/scripts/check-installation.mjs",
				"references/tool-index.md",
				"wechatide-tools/references/tools.yaml",
			},
		},
		{
			name:  "cli",
			group: cliSkill,
			want:  1,
			paths: []string{"SKILL.md"},
		},
		{
			name:  "wechatide_bridge",
			group: bridgeSkill,
			want:  1,
			paths: []string{"SKILL.md"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files, err := tc.group.files()
			if err != nil {
				t.Fatalf("files: %v", err)
			}
			if len(files) != tc.want {
				t.Fatalf("files = %d, want %d", len(files), tc.want)
			}
			for _, want := range tc.paths {
				if !containsString(files, want) {
					t.Errorf("missing %q", want)
				}
			}
		})
	}
}

func TestReadSkillFileRejectsTraversal(t *testing.T) {
	for _, g := range []skillGroup{wechatideSkill, cliSkill, bridgeSkill} {
		for _, p := range []string{"../SKILL.md", "../../etc/passwd", "/etc/passwd", `..\SKILL.md`, ".", ""} {
			if _, err := g.read(p); err == nil {
				t.Errorf("%s.read(%q) succeeded, want error", g.Name, p)
			}
		}
	}
}

func TestReadSkillFileAcceptsWindowsSeparators(t *testing.T) {
	data, err := wechatideSkill.read(`skills\automator\SKILL.md`)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "automation_navigate") {
		t.Error("automator skill does not contain the upstream automation tools")
	}
}

func TestCLISkillIsReadable(t *testing.T) {
	data, err := cliSkill.read("SKILL.md")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(data), "--auto-port") {
		t.Error("cli skill does not document --auto-port")
	}
}

func TestSkillsAreIndependent(t *testing.T) {
	cli, err := cliSkill.read("SKILL.md")
	if err != nil {
		t.Fatalf("read cli: %v", err)
	}
	for _, forbidden := range []string{"wechatide_skill", "wechatide://", "open_project_window"} {
		if strings.Contains(string(cli), forbidden) {
			t.Errorf("cli skill must not document wechatide operations, found %q", forbidden)
		}
	}

	ide, err := wechatideSkill.read("SKILL.md")
	if err != nil {
		t.Fatalf("read wechatide: %v", err)
	}
	for _, forbidden := range []string{"open_automation", "automation_status", "wechatcli"} {
		if strings.Contains(string(ide), forbidden) {
			t.Errorf("wechatide skill must not depend on the automation port, found %q", forbidden)
		}
	}
}
