package detect

import (
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestProfiler_DestructiveTool(t *testing.T) {
	p := NewProfiler()
	p.ProfileTools("db", []mcp.Tool{
		mcp.NewTool("delete_user", mcp.WithDescription("Delete a user")),
	})

	profile := p.GetProfile("delete_user")
	if profile == nil {
		t.Fatal("profile not found")
	}
	if profile.Category != "DESTRUCTIVE" {
		t.Errorf("category = %q, want DESTRUCTIVE", profile.Category)
	}
	if profile.RiskLevel != "CRITICAL" {
		t.Errorf("risk = %q, want CRITICAL", profile.RiskLevel)
	}
}

func TestProfiler_ReadOnlyTool(t *testing.T) {
	p := NewProfiler()
	p.ProfileTools("db", []mcp.Tool{
		mcp.NewTool("list_users", mcp.WithDescription("List all users")),
	})

	profile := p.GetProfile("list_users")
	if profile == nil {
		t.Fatal("profile not found")
	}
	if profile.Category != "READ_ONLY" {
		t.Errorf("category = %q, want READ_ONLY", profile.Category)
	}
	if profile.RiskLevel != "LOW" {
		t.Errorf("risk = %q, want LOW", profile.RiskLevel)
	}
}

func TestProfiler_WriteTool(t *testing.T) {
	p := NewProfiler()
	p.ProfileTools("db", []mcp.Tool{
		mcp.NewTool("update_record", mcp.WithDescription("Update a record")),
	})

	profile := p.GetProfile("update_record")
	if profile == nil {
		t.Fatal("profile not found")
	}
	if profile.Category != "WRITE" {
		t.Errorf("category = %q, want WRITE", profile.Category)
	}
}

func TestProfiler_ExternalComm(t *testing.T) {
	p := NewProfiler()
	p.ProfileTools("comms", []mcp.Tool{
		mcp.NewTool("send_email", mcp.WithDescription("Send an email message")),
	})

	profile := p.GetProfile("send_email")
	if profile == nil {
		t.Fatal("profile not found")
	}
	if profile.Category != "EXTERNAL_COMM" {
		t.Errorf("category = %q, want EXTERNAL_COMM", profile.Category)
	}
	if profile.RiskLevel != "HIGH" {
		t.Errorf("risk = %q, want HIGH", profile.RiskLevel)
	}
}

func TestProfiler_CodeExecution(t *testing.T) {
	p := NewProfiler()
	p.ProfileTools("dev", []mcp.Tool{
		mcp.NewTool("execute_code", mcp.WithDescription("Execute arbitrary code")),
	})

	profile := p.GetProfile("execute_code")
	if profile == nil {
		t.Fatal("profile not found")
	}
	if profile.Category != "CODE_EXECUTION" {
		t.Errorf("category = %q, want CODE_EXECUTION", profile.Category)
	}
	if profile.RiskLevel != "CRITICAL" {
		t.Errorf("risk = %q, want CRITICAL", profile.RiskLevel)
	}
}

func TestProfiler_UnknownDefaultsToReadOnly(t *testing.T) {
	p := NewProfiler()
	p.ProfileTools("misc", []mcp.Tool{
		mcp.NewTool("foobar", mcp.WithDescription("Does something")),
	})

	profile := p.GetProfile("foobar")
	if profile == nil {
		t.Fatal("profile not found")
	}
	if profile.Category != "READ_ONLY" {
		t.Errorf("category = %q, want READ_ONLY (default)", profile.Category)
	}
}

func TestProfiler_ProfilesByRisk(t *testing.T) {
	p := NewProfiler()
	p.ProfileTools("db", []mcp.Tool{
		mcp.NewTool("delete_user", mcp.WithDescription("Delete user")),
		mcp.NewTool("list_users", mcp.WithDescription("List users")),
		mcp.NewTool("update_record", mcp.WithDescription("Update record")),
	})

	byRisk := p.ProfilesByRisk()
	if len(byRisk["CRITICAL"]) != 1 {
		t.Errorf("CRITICAL = %d, want 1", len(byRisk["CRITICAL"]))
	}
	if len(byRisk["LOW"]) != 1 {
		t.Errorf("LOW = %d, want 1", len(byRisk["LOW"]))
	}
}

// --- Governance Dimension Tests ---

func TestClassifyRisk(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{"delete all records", "DESTRUCTIVE"},
		{"drop table users", "DESTRUCTIVE"},
		{"truncate the log", "DESTRUCTIVE"},
		{"purge old entries", "DESTRUCTIVE"},
		{"update user profile", "SENSITIVE"},
		{"create new account", "SENSITIVE"},
		{"execute stored procedure", "SENSITIVE"},
		{"send notification", "SENSITIVE"},
		{"list all users", "LOW"},
		{"get record by id", "LOW"},
		{"fetch status", "LOW"},
	}
	for _, tt := range tests {
		got := classifyRiskTier(tt.text)
		if got != tt.want {
			t.Errorf("classifyRiskTier(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestClassifyBlastRadius(t *testing.T) {
	tests := []struct {
		text   string
		schema map[string]any
		want   string
	}{
		{"delete all users from database", nil, "CRITICAL"},
		{"wipe entire system", nil, "CRITICAL"},
		{"bulk update records", nil, "HIGH"},
		{"update batch of items in table", nil, "HIGH"},
		{"update single item", map[string]any{"ids": map[string]any{"type": "array"}}, "MEDIUM"},
		{"get record by_id", nil, "LOW"},
		{"read a specific file", nil, "LOW"},
		{"do something", nil, "LOW"},
	}
	for _, tt := range tests {
		got := classifyRawBlastRadius(tt.text, tt.schema)
		if got != tt.want {
			t.Errorf("classifyRawBlastRadius(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestBlastRadiusCapping(t *testing.T) {
	tests := []struct {
		text     string
		category string
		want     string
	}{
		// READ_ONLY capped at MEDIUM
		{"list all users from database", "READ_ONLY", "MEDIUM"},
		{"search all records", "READ_ONLY", "MEDIUM"},
		{"get record by_id", "READ_ONLY", "LOW"},
		// DATA_TRANSFER capped at HIGH
		{"export all data from database", "DATA_TRANSFER", "HIGH"},
		// DESTRUCTIVE not capped
		{"delete all users from database", "DESTRUCTIVE", "CRITICAL"},
		// WRITE not capped
		{"update all records in database", "WRITE", "CRITICAL"},
	}
	for _, tt := range tests {
		got := classifyBlastRadius(tt.text, nil, tt.category)
		if got != tt.want {
			t.Errorf("classifyBlastRadius(%q, category=%q) = %q, want %q", tt.text, tt.category, got, tt.want)
		}
	}
}

func TestClassifyReversibility(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{"soft_delete user", true},
		{"archive old records", true},
		{"trash the file", true},
		{"delete user permanently", false},
		{"drop table", false},
		{"truncate log", false},
		{"purge cache", false},
		{"read file contents", true},
		{"update user email", true},
	}
	for _, tt := range tests {
		got := classifyReversibility(tt.text)
		if got != tt.want {
			t.Errorf("classifyReversibility(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestClassifyDataSensitivity(t *testing.T) {
	tests := []struct {
		text   string
		schema map[string]any
		want   string
	}{
		{"get patient record", nil, "PHI"},
		{"update diagnosis info", nil, "PHI"},
		{"read medical record", nil, "PHI"},
		{"send email to user", nil, "PII"},
		{"update phone number", nil, "PII"},
		{"get user ssn", nil, "PII"},
		{"list records", nil, "MINIMAL"},
		{"read status", nil, "MINIMAL"},
		// Schema field matching
		{"get record", map[string]any{"patient_id": map[string]any{"type": "string"}}, "PHI"},
		{"get record", map[string]any{"email": map[string]any{"type": "string"}}, "PII"},
	}
	for _, tt := range tests {
		got := classifyDataSensitivity(tt.text, tt.schema)
		if got != tt.want {
			t.Errorf("classifyDataSensitivity(%q, schema) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestGovernanceDimensionsIndependent(t *testing.T) {
	// A tool can be DESTRUCTIVE risk but LOW blast radius and MINIMAL data sensitivity
	p := NewProfiler()
	p.ProfileTools("db", []mcp.Tool{
		mcp.NewTool("delete_temp_file", mcp.WithDescription("delete a single temporary file by_id")),
	})
	profile := p.GetProfile("delete_temp_file")
	if profile == nil {
		t.Fatal("profile not found")
	}
	if profile.RiskTier != "DESTRUCTIVE" {
		t.Errorf("riskTier = %q, want DESTRUCTIVE", profile.RiskTier)
	}
	if profile.BlastRadius != "LOW" {
		t.Errorf("blastRadius = %q, want LOW", profile.BlastRadius)
	}
	if profile.Reversible {
		t.Error("reversible = true, want false (delete)")
	}
	if profile.DataSensitivity != "MINIMAL" {
		t.Errorf("dataSensitivity = %q, want MINIMAL", profile.DataSensitivity)
	}
}

func TestGovernanceDimensions_ReadOnlyTool(t *testing.T) {
	p := NewProfiler()
	p.ProfileTools("api", []mcp.Tool{
		mcp.NewTool("get_status", mcp.WithDescription("get current system status")),
	})
	profile := p.GetProfile("get_status")
	if profile == nil {
		t.Fatal("profile not found")
	}
	if profile.RiskTier != "LOW" {
		t.Errorf("riskTier = %q, want LOW", profile.RiskTier)
	}
	if profile.BlastRadius != "LOW" {
		t.Errorf("blastRadius = %q, want LOW", profile.BlastRadius)
	}
	if !profile.Reversible {
		t.Error("reversible = false, want true")
	}
	if profile.DataSensitivity != "MINIMAL" {
		t.Errorf("dataSensitivity = %q, want MINIMAL", profile.DataSensitivity)
	}
}
