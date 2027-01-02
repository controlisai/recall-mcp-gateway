package attributes

import (
	"database/sql"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Mapping defines how to extract a governance attribute from tool arguments.
type Mapping struct {
	ID         string `json:"id"`
	TeamID     string `json:"team_id"`
	ToolName   string `json:"tool_name"`   // which tool
	ServerName string `json:"server_name"` // "*" = all servers
	ArgPath    string `json:"arg_path"`    // dot-notation: "amount" or "payload.transaction.amount"
	AttrName   string `json:"attr_name"`   // governance attribute name: "transaction_amount"
	AttrType   string `json:"attr_type"`   // number, string, boolean
	CreatedAt  time.Time `json:"created_at"`
}

// Extractor resolves custom governance attributes from tool call arguments.
type Extractor struct {
	mu       sync.RWMutex
	mappings []*Mapping
	db       *sql.DB
}

// NewExtractor creates an attribute extractor.
func NewExtractor(db *sql.DB) *Extractor {
	return &Extractor{db: db}
}

// SetMappings replaces attribute mappings.
func (e *Extractor) SetMappings(mappings []*Mapping) {
	e.mu.Lock()
	e.mappings = mappings
	e.mu.Unlock()
}

// Extract returns custom governance attributes for a tool call.
func (e *Extractor) Extract(toolName, serverName string, args map[string]any) map[string]any {
	e.mu.RLock()
	mappings := e.mappings
	e.mu.RUnlock()

	result := map[string]any{}
	for _, m := range mappings {
		if m.ToolName != toolName && m.ToolName != "*" {
			continue
		}
		if m.ServerName != "*" && m.ServerName != serverName {
			continue
		}

		raw := resolveJSONPath(args, m.ArgPath)
		if raw == nil {
			continue
		}

		typed := coerceType(raw, m.AttrType)
		if typed != nil {
			result[m.AttrName] = typed
		}
	}
	return result
}

// resolveJSONPath traverses a map using dot-notation.
// e.g., "payload.transaction.amount" → args["payload"]["transaction"]["amount"]
func resolveJSONPath(args map[string]any, path string) any {
	parts := strings.Split(path, ".")
	var current any = args
	for _, part := range parts {
		m, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current, ok = m[part]
		if !ok {
			return nil
		}
	}
	return current
}

// coerceType converts a value to the expected type. Returns nil on mismatch.
func coerceType(value any, attrType string) any {
	switch attrType {
	case "number":
		switch v := value.(type) {
		case float64:
			return v
		case int:
			return float64(v)
		case int64:
			return float64(v)
		case string:
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				return f
			}
		}
		return nil // type mismatch → fail-open (no attr)
	case "string":
		if s, ok := value.(string); ok {
			return s
		}
		return nil
	case "boolean":
		if b, ok := value.(bool); ok {
			return b
		}
		return nil
	default:
		return value // unknown type → pass through
	}
}

// CreateSchema creates the attribute_mappings table.
func (e *Extractor) CreateSchema() error {
	_, err := e.db.Exec(`
		CREATE TABLE IF NOT EXISTS attribute_mappings (
			id          TEXT PRIMARY KEY,
			team_id     TEXT NOT NULL,
			tool_name   TEXT NOT NULL,
			server_name TEXT DEFAULT '*',
			arg_path    TEXT NOT NULL,
			attr_name   TEXT NOT NULL,
			attr_type   TEXT NOT NULL,
			created_at  TEXT NOT NULL
		)
	`)
	return err
}

// LoadMappings loads attribute mappings from the database.
func (e *Extractor) LoadMappings() error {
	rows, err := e.db.Query("SELECT id, team_id, tool_name, server_name, arg_path, attr_name, attr_type, created_at FROM attribute_mappings")
	if err != nil {
		return err
	}
	defer rows.Close()

	var mappings []*Mapping
	for rows.Next() {
		var m Mapping
		var createdAt string
		if err := rows.Scan(&m.ID, &m.TeamID, &m.ToolName, &m.ServerName, &m.ArgPath, &m.AttrName, &m.AttrType, &createdAt); err != nil {
			return err
		}
		m.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		mappings = append(mappings, &m)
	}
	e.SetMappings(mappings)
	return rows.Err()
}

// SaveMapping persists an attribute mapping.
func (e *Extractor) SaveMapping(m *Mapping) error {
	if m.ID == "" {
		m.ID = uuid.New().String()
	}
	if m.ServerName == "" {
		m.ServerName = "*"
	}
	m.CreatedAt = time.Now().UTC()

	_, err := e.db.Exec(`
		INSERT OR REPLACE INTO attribute_mappings (id, team_id, tool_name, server_name, arg_path, attr_name, attr_type, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.TeamID, m.ToolName, m.ServerName, m.ArgPath, m.AttrName, m.AttrType,
		m.CreatedAt.Format(time.RFC3339),
	)
	return err
}
