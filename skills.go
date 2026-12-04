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

//go:embed webridge-skill
var webridgeSkillFS embed.FS

// webridgeSkill is the only skill the bridge bundles: the SKILL.md overview,
// the functional skill directories, and the shared references under one root.
var webridgeSkill = skillGroup{
	Name:    "webridge",
	FS:      webridgeSkillFS,
	Root:    "webridge-skill",
	URIBase: "webridge://skill/",
}

// skillGroup is one independently maintained skill directory. Registering a
// group adds a list/read tool and one MCP resource per file.
type skillGroup struct {
	Name    string
	FS      embed.FS
	Root    string
	URIBase string
}

type skillInput struct {
	Path string `json:"path,omitempty" jsonschema:"relative path inside the selected bundled skill, for example SKILL.md or automator/SKILL.md; omit to list every file"`
}

type skillDocument struct {
	Path    string   `json:"path,omitempty"`
	Content string   `json:"content,omitempty"`
	Files   []string `json:"files,omitempty"`
}

func (g skillGroup) uri(rel string) string {
	return g.URIBase + rel
}

func (g skillGroup) files() ([]string, error) {
	var files []string
	err := fs.WalkDir(g.FS, g.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, g.Root+"/")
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

func (g skillGroup) read(rel string) ([]byte, error) {
	rel, err := normalizeSkillPath(rel)
	if err != nil {
		return nil, err
	}
	return g.FS.ReadFile(g.Root + "/" + rel)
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

// addSkillTool registers the list/read tool for one skill group. Adding files
// under the embedded directory is enough to expose them; no server change.
func addSkillTool(server *mcp.Server, g skillGroup) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        g.Name + "_skill",
		Description: fmt.Sprintf("List or read the bundled %s skill. Call without a path to list every file, then pass a relative path to read one. The same files are exposed as %s<path> resources.", g.Name, g.URIBase),
	}, func(_ context.Context, _ *mcp.CallToolRequest, in skillInput) (*mcp.CallToolResult, skillDocument, error) {
		if in.Path == "" {
			files, err := g.files()
			if err != nil {
				return nil, skillDocument{}, err
			}
			return nil, skillDocument{Files: files}, nil
		}
		data, err := g.read(in.Path)
		if err != nil {
			return nil, skillDocument{}, err
		}
		return nil, skillDocument{Path: in.Path, Content: string(data)}, nil
	})
}

// registerSkillResources exposes every file of the given skill groups as MCP
// resources. Clients that do not implement resources can use the tools instead.
func registerSkillResources(server *mcp.Server, groups ...skillGroup) error {
	for _, g := range groups {
		files, err := g.files()
		if err != nil {
			return err
		}
		for _, rel := range files {
			data, err := g.read(rel)
			if err != nil {
				return fmt.Errorf("read embedded skill %q: %w", rel, err)
			}
			uri := g.uri(rel)
			mimeType := skillMIME(rel)
			server.AddResource(&mcp.Resource{
				URI:         uri,
				Name:        g.Name + "/" + rel,
				Description: g.Name + " skill: " + rel,
				MIMEType:    mimeType,
				Size:        int64(len(data)),
			}, func(_ context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				data, err := g.read(rel)
				if err != nil {
					return nil, mcp.ResourceNotFoundError(uri)
				}
				return &mcp.ReadResourceResult{
					Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mimeType, Text: string(data)}},
				}, nil
			})
		}
	}
	return nil
}
