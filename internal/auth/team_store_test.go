package auth

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func setupTeamTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	// Create agents table (needed by TeamStore for agent count / assignment checks)
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS agents (
			id TEXT PRIMARY KEY,
			org_id TEXT DEFAULT '',
			token_hash TEXT DEFAULT '',
			archetype TEXT DEFAULT '',
			product TEXT DEFAULT '',
			source TEXT DEFAULT '',
			expires_at TEXT DEFAULT '',
			server_access_restricted INTEGER DEFAULT 0,
			allowed_servers TEXT DEFAULT '',
			blocked_tools TEXT DEFAULT '',
			hidden_tools TEXT DEFAULT '',
			acknowledged_tools TEXT DEFAULT '',
			data TEXT DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT ''
		)
	`)
	if err != nil {
		t.Fatal(err)
	}

	return db
}

func TestTeamStoreCRUD(t *testing.T) {
	db := setupTeamTestDB(t)
	store := NewTeamStore(db)
	if err := store.CreateSchema(); err != nil {
		t.Fatal(err)
	}

	// Create
	team := &Team{Name: "Engineering", Description: "Eng team"}
	if err := store.Create(team); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if team.ID == "" {
		t.Fatal("expected non-empty ID")
	}

	// Get
	got, err := store.Get(team.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Engineering" {
		t.Errorf("expected Engineering, got %s", got.Name)
	}

	// GetByName
	got, err = store.GetByName("Engineering")
	if err != nil {
		t.Fatalf("GetByName: %v", err)
	}
	if got.ID != team.ID {
		t.Errorf("expected %s, got %s", team.ID, got.ID)
	}

	// List
	teams, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(teams) != 1 {
		t.Fatalf("expected 1 team, got %d", len(teams))
	}

	// Update
	got.Name = "Platform"
	got.Description = "Platform team"
	if err := store.Update(got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got2, _ := store.Get(team.ID)
	if got2.Name != "Platform" {
		t.Errorf("expected Platform, got %s", got2.Name)
	}

	// Count
	count, err := store.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1, got %d", count)
	}

	// Delete — should fail (last team)
	if err := store.Delete(team.ID); err == nil {
		t.Fatal("expected error deleting last team")
	}

	// Create another team so we can delete the first
	team2 := &Team{Name: "Ops"}
	if err := store.Create(team2); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(team.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got3, _ := store.Get(team.ID)
	if got3 != nil {
		t.Fatal("expected nil after delete")
	}
}

func TestTeamStoreDuplicateName(t *testing.T) {
	db := setupTeamTestDB(t)
	store := NewTeamStore(db)
	store.CreateSchema()

	store.Create(&Team{Name: "Alpha"})
	err := store.Create(&Team{Name: "Alpha"})
	if err == nil {
		t.Fatal("expected duplicate name error")
	}
}

func TestTeamMembership(t *testing.T) {
	db := setupTeamTestDB(t)
	ts := NewTeamStore(db)
	ts.CreateSchema()

	us := NewUserStore(db)
	us.CreateSchema()

	// Create team and user
	team := &Team{Name: "Eng"}
	ts.Create(team)
	user := &User{Email: "alice@test.com", Name: "Alice"}
	us.Create(user)

	// Add member
	if err := ts.AddMember(team.ID, user.ID); err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	// Get members
	members, err := ts.GetMembers(team.ID)
	if err != nil {
		t.Fatalf("GetMembers: %v", err)
	}
	if len(members) != 1 || members[0].Email != "alice@test.com" {
		t.Fatalf("expected [alice@test.com], got %v", members)
	}

	// Member count
	mc, _ := ts.MemberCount(team.ID)
	if mc != 1 {
		t.Errorf("expected member count 1, got %d", mc)
	}

	// GetTeamsForUser
	teams, err := ts.GetTeamsForUser(user.ID)
	if err != nil {
		t.Fatalf("GetTeamsForUser: %v", err)
	}
	if len(teams) != 1 || teams[0].ID != team.ID {
		t.Fatal("expected user to belong to team")
	}

	// GetTeamIDsForUser
	ids, err := ts.GetTeamIDsForUser(user.ID)
	if err != nil {
		t.Fatalf("GetTeamIDsForUser: %v", err)
	}
	if len(ids) != 1 || ids[0] != team.ID {
		t.Fatal("expected team ID list")
	}

	// Duplicate add — should not error (INSERT OR IGNORE)
	if err := ts.AddMember(team.ID, user.ID); err != nil {
		t.Fatalf("duplicate AddMember: %v", err)
	}
	mc2, _ := ts.MemberCount(team.ID)
	if mc2 != 1 {
		t.Errorf("expected 1 after duplicate, got %d", mc2)
	}

	// Remove member
	if err := ts.RemoveMember(team.ID, user.ID); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	mc3, _ := ts.MemberCount(team.ID)
	if mc3 != 0 {
		t.Errorf("expected 0 after remove, got %d", mc3)
	}
}

func TestTeamDeleteWithAgents(t *testing.T) {
	db := setupTeamTestDB(t)
	ts := NewTeamStore(db)
	ts.CreateSchema()

	team := &Team{Name: "Eng"}
	ts.Create(team)
	team2 := &Team{Name: "Ops"}
	ts.Create(team2)

	// Insert an agent assigned to the team
	db.Exec("INSERT INTO agents (id, org_id, updated_at) VALUES ('agent-1', ?, '')", team.ID)

	// Delete should fail
	err := ts.Delete(team.ID)
	if err == nil {
		t.Fatal("expected error: team has agents")
	}
}

func TestSeedDefaultTeam(t *testing.T) {
	db := setupTeamTestDB(t)
	ts := NewTeamStore(db)
	ts.CreateSchema()

	// Insert some agents with empty org_id
	db.Exec("INSERT INTO agents (id, org_id, updated_at) VALUES ('a1', '', '')")
	db.Exec("INSERT INTO agents (id, org_id, updated_at) VALUES ('a2', '', '')")

	if err := ts.SeedDefaultTeam(); err != nil {
		t.Fatalf("SeedDefaultTeam: %v", err)
	}

	teams, _ := ts.List()
	if len(teams) != 1 {
		t.Fatalf("expected 1 team, got %d", len(teams))
	}
	if teams[0].Name != "Default" {
		t.Errorf("expected Default, got %s", teams[0].Name)
	}

	// Check agents were assigned
	ac, _ := ts.AgentCount(teams[0].ID)
	if ac != 2 {
		t.Errorf("expected 2 agents assigned, got %d", ac)
	}

	// Second call should be no-op
	if err := ts.SeedDefaultTeam(); err != nil {
		t.Fatalf("second SeedDefaultTeam: %v", err)
	}
	teams2, _ := ts.List()
	if len(teams2) != 1 {
		t.Fatal("expected still 1 team")
	}
}

func TestGetTeamForAgent(t *testing.T) {
	db := setupTeamTestDB(t)
	ts := NewTeamStore(db)
	ts.CreateSchema()

	team := &Team{Name: "Eng"}
	ts.Create(team)

	// Agent with team
	db.Exec("INSERT INTO agents (id, org_id, updated_at) VALUES ('a1', ?, '')", team.ID)
	got, err := ts.GetTeamForAgent("a1")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != team.ID {
		t.Fatal("expected team for agent")
	}

	// Agent without team
	db.Exec("INSERT INTO agents (id, org_id, updated_at) VALUES ('a2', '', '')")
	got2, err := ts.GetTeamForAgent("a2")
	if err != nil {
		t.Fatal(err)
	}
	if got2 != nil {
		t.Fatal("expected nil for unassigned agent")
	}
}
