package upstream

import (
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestDiffTools_Added(t *testing.T) {
	prev := []mcp.Tool{{Name: "read_file"}}
	curr := []mcp.Tool{{Name: "read_file"}, {Name: "write_file", Description: "Write a file"}}

	changes := DiffTools("test-server", prev, curr)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].ChangeType != SchemaToolAdded || changes[0].ToolName != "write_file" {
		t.Errorf("expected ADDED write_file, got %s %s", changes[0].ChangeType, changes[0].ToolName)
	}
	if changes[0].Impact != 1 {
		t.Errorf("impact = %d, want 1", changes[0].Impact)
	}
}

func TestDiffTools_Removed(t *testing.T) {
	prev := []mcp.Tool{{Name: "read_file"}, {Name: "delete_file"}}
	curr := []mcp.Tool{{Name: "read_file"}}

	changes := DiffTools("test-server", prev, curr)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].ChangeType != SchemaToolRemoved || changes[0].ToolName != "delete_file" {
		t.Errorf("expected REMOVED delete_file, got %s %s", changes[0].ChangeType, changes[0].ToolName)
	}
	if changes[0].Impact != 2 {
		t.Errorf("impact = %d, want 2 (breaking)", changes[0].Impact)
	}
}

func TestDiffTools_Changed_Description(t *testing.T) {
	prev := []mcp.Tool{{Name: "read_file", Description: "Read a file"}}
	curr := []mcp.Tool{{Name: "read_file", Description: "Read a file from disk"}}

	changes := DiffTools("test-server", prev, curr)
	if len(changes) != 1 {
		t.Fatalf("expected 1 change, got %d", len(changes))
	}
	if changes[0].ChangeType != SchemaToolChanged {
		t.Errorf("expected CHANGED, got %s", changes[0].ChangeType)
	}
	if changes[0].Impact != 0 {
		t.Errorf("description-only change should be impact 0, got %d", changes[0].Impact)
	}
}

func TestDiffTools_NoChanges(t *testing.T) {
	tools := []mcp.Tool{{Name: "read_file", Description: "Read"}}
	changes := DiffTools("test-server", tools, tools)
	if len(changes) != 0 {
		t.Errorf("expected 0 changes, got %d", len(changes))
	}
}

func TestDiffTools_Empty(t *testing.T) {
	changes := DiffTools("test-server", nil, nil)
	if len(changes) != 0 {
		t.Errorf("expected 0 changes for empty lists, got %d", len(changes))
	}
}
