package upstream

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

// SchemaChangeType describes what changed in a tool schema.
type SchemaChangeType string

const (
	SchemaToolAdded   SchemaChangeType = "ADDED"
	SchemaToolRemoved SchemaChangeType = "REMOVED"
	SchemaToolChanged SchemaChangeType = "CHANGED"
)

// SchemaChange records a single tool schema change detected on refresh.
type SchemaChange struct {
	ServerName string           `json:"serverName"`
	ToolName   string           `json:"toolName"`
	ChangeType SchemaChangeType `json:"changeType"`
	Details    string           `json:"details,omitempty"`
	Timestamp  time.Time        `json:"timestamp"`
	Impact     int              `json:"impact"` // 0=cosmetic, 1=minor, 2=breaking
}

// DiffTools compares previous and current tool lists, returning detected changes.
func DiffTools(serverName string, previous, current []mcp.Tool) []SchemaChange {
	now := time.Now()
	prevMap := make(map[string]mcp.Tool, len(previous))
	for _, t := range previous {
		prevMap[t.Name] = t
	}
	currMap := make(map[string]mcp.Tool, len(current))
	for _, t := range current {
		currMap[t.Name] = t
	}

	var changes []SchemaChange

	// Check for added and changed tools
	for name, curr := range currMap {
		prev, existed := prevMap[name]
		if !existed {
			changes = append(changes, SchemaChange{
				ServerName: serverName,
				ToolName:   name,
				ChangeType: SchemaToolAdded,
				Details:    curr.Description,
				Timestamp:  now,
				Impact:     1, // minor — new capability
			})
			continue
		}
		// Check for changes
		if details, impact := diffTool(prev, curr); details != "" {
			changes = append(changes, SchemaChange{
				ServerName: serverName,
				ToolName:   name,
				ChangeType: SchemaToolChanged,
				Details:    details,
				Timestamp:  now,
				Impact:     impact,
			})
		}
	}

	// Check for removed tools
	for name := range prevMap {
		if _, exists := currMap[name]; !exists {
			changes = append(changes, SchemaChange{
				ServerName: serverName,
				ToolName:   name,
				ChangeType: SchemaToolRemoved,
				Details:    "tool removed",
				Timestamp:  now,
				Impact:     2, // breaking
			})
		}
	}

	return changes
}

func diffTool(prev, curr mcp.Tool) (string, int) {
	var details []string
	impact := 0

	if prev.Description != curr.Description {
		details = append(details, "description changed")
	}

	// Compare input schemas by JSON serialization
	prevSchema, _ := json.Marshal(prev.InputSchema)
	currSchema, _ := json.Marshal(curr.InputSchema)
	if string(prevSchema) != string(currSchema) {
		details = append(details, "input schema changed")
		impact = 2 // breaking
	}

	if len(details) == 0 {
		return "", 0
	}
	return fmt.Sprintf("%s", joinStrings(details, "; ")), impact
}

func joinStrings(parts []string, sep string) string {
	if len(parts) == 0 {
		return ""
	}
	result := parts[0]
	for _, p := range parts[1:] {
		result += sep + p
	}
	return result
}
