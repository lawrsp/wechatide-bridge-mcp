package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//go:embed skills/wechatide-skill
var embeddedSkills embed.FS

const embeddedSkillRoot = "skills/wechatide-skill"

type skillInput struct {
	Path string `json:"path,omitempty" jsonschema:"relative path inside the wechatide-skill group, for example skills/automator/SKILL.md; omit to list every file"`
}

type skillDocument struct {
	Path    string   `json:"path,omitempty"`
	Content string   `json:"content,omitempty"`
	Files   []string `json:"files,omitempty"`
}

func skillURI(rel string) string {
	return "wechatide://skill/" + rel
}

func skillFiles() ([]string, error) {
	var files []string
	err := fs.WalkDir(embeddedSkills, embeddedSkillRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, embeddedSkillRoot+"/")
		if rel == p {
			return fmt.Errorf("unexpected embedded skill path %q", p)
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func normalizeSkillPath(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimPrefix(p, "/")
	if p == "" || p == "." {
		return "", errors.New("path is required")
	}
	if strings.Contains(p, "..") || !fs.ValidPath(p) {
		return "", fmt.Errorf("invalid skill path %q", p)
	}
	return p, nil
}

func readSkillFile(rel string) ([]byte, error) {
	rel, err := normalizeSkillPath(rel)
	if err != nil {
		return nil, err
	}
	return embeddedSkills.ReadFile(embeddedSkillRoot + "/" + rel)
}

func skillMIME(rel string) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".md":
		return "text/markdown"
	case ".yaml", ".yml":
		return "application/yaml"
	case ".js", ".mjs":
		return "text/javascript"
	default:
		return "text/plain"
	}
}

// registerSkillResources exposes every bundled skill file as an MCP resource.
// The same content is also reachable through the wechatide_skill tool for
// clients that do not implement resources.
func registerSkillResources(server *mcp.Server) error {
	files, err := skillFiles()
	if err != nil {
		return err
	}
	for _, rel := range files {
		data, err := readSkillFile(rel)
		if err != nil {
			return fmt.Errorf("read embedded skill %q: %w", rel, err)
		}
		uri := skillURI(rel)
		mimeType := skillMIME(rel)
		server.AddResource(&mcp.Resource{
			URI:         uri,
			Name:        rel,
			Description: "wechatide-skill: " + rel,
			MIMEType:    mimeType,
			Size:        int64(len(data)),
		}, func(_ context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			data, err := readSkillFile(rel)
			if err != nil {
				return nil, mcp.ResourceNotFoundError(uri)
			}
			return &mcp.ReadResourceResult{
				Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mimeType, Text: string(data)}},
			}, nil
		})
	}
	return nil
}
