package gateway

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/PierreOliveira1/pandora/internal/core"
)

func (g *Gateway) addSkillsTool(server *mcp.Server, skills []core.SkillView) {
	names := make([]string, 0, len(skills))
	lines := make([]string, 0, len(skills))
	for _, skill := range skills {
		names = append(names, skill.Name)
		lines = append(lines, fmt.Sprintf("- %s: %s", skill.Name, oneLine(skill.Description, 200)))
	}
	description := "Load one of the user's skills: instructions the user saved for a kind of task. When a task matches a skill below, call this with its name and follow what it returns. Skills:\n" + strings.Join(lines, "\n")

	server.AddTool(&mcp.Tool{
		Name:        "pandora_skill",
		Description: description,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{
					"type":        "string",
					"description": "name of the skill",
					"enum":        names,
				},
				"file": map[string]any{
					"type":        "string",
					"description": "file inside the skill (default SKILL.md)",
				},
			},
			"required": []string{"name"},
		},
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args struct {
			Name string `json:"name"`
			File string `json:"file"`
		}
		if err := decodeArguments(req, &args); err != nil {
			return toolError("invalid arguments: " + err.Error()), nil
		}
		content, err := g.core.LibrarySkillFile(callContext(ctx, req), args.Name, args.File)
		if err != nil {
			return toolError(err.Error()), nil
		}
		if args.File != "" && args.File != "SKILL.md" {
			return toolText(content), nil
		}
		files, err := g.core.LibrarySkillFiles(callContext(ctx, req), args.Name)
		if err != nil {
			return toolError(err.Error()), nil
		}
		others := make([]string, 0, len(files))
		for _, file := range files {
			if file != "SKILL.md" {
				others = append(others, file)
			}
		}
		if len(others) > 0 {
			content += "\n\nOther files in this skill: " + strings.Join(others, ", ") + " (call pandora_skill with file to read one)"
		}
		return toolText(content), nil
	})
}

func oneLine(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "..."
}
