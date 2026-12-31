package store

import (
	"database/sql"
	"time"
)

// SaveToolAcknowledgment upserts a tool acknowledgment.
func (g *GatewayDB) SaveToolAcknowledgment(server, tool string) (time.Time, error) {
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	if g.isPostgres {
		_, err := g.db.Exec(`
			INSERT INTO tool_acknowledgments (server, tool, acknowledged_at)
			VALUES ($1, $2, $3)
			ON CONFLICT (server, tool) DO UPDATE SET acknowledged_at = EXCLUDED.acknowledged_at`,
			server, tool, nowStr)
		return now, err
	}
	_, err := g.db.Exec(`
		INSERT OR REPLACE INTO tool_acknowledgments (server, tool, acknowledged_at)
		VALUES (?, ?, ?)`,
		server, tool, nowStr)
	return now, err
}

// GetToolAcknowledgment returns the acknowledgment time for a tool, or zero time if not acknowledged.
func (g *GatewayDB) GetToolAcknowledgment(server, tool string) (time.Time, bool, error) {
	var ackStr string
	var err error
	if g.isPostgres {
		err = g.db.QueryRow(`SELECT acknowledged_at FROM tool_acknowledgments WHERE server = $1 AND tool = $2`, server, tool).Scan(&ackStr)
	} else {
		err = g.db.QueryRow(`SELECT acknowledged_at FROM tool_acknowledgments WHERE server = ? AND tool = ?`, server, tool).Scan(&ackStr)
	}
	if err == sql.ErrNoRows {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	t, _ := time.Parse(time.RFC3339, ackStr)
	return t, true, nil
}
