package auth

import (
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// --- UserStore Tests ---

func TestUserStore_CreateAndGet(t *testing.T) {
	db := testDB(t)
	store := NewUserStore(db)
	if err := store.CreateSchema(); err != nil {
		t.Fatal(err)
	}

	user := &User{Email: "alice@example.com", Name: "Alice", RoleID: "admin"}
	if err := store.Create(user); err != nil {
		t.Fatal(err)
	}

	got, err := store.GetByID(user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("expected user, got nil")
	}
	if got.Email != "alice@example.com" {
		t.Errorf("email = %q, want alice@example.com", got.Email)
	}
	if got.RoleID != "admin" {
		t.Errorf("role = %q, want admin", got.RoleID)
	}
}

func TestUserStore_GetByEmail(t *testing.T) {
	db := testDB(t)
	store := NewUserStore(db)
	store.CreateSchema()

	store.Create(&User{Email: "bob@example.com", Name: "Bob"})

	got, _ := store.GetByEmail("bob@example.com")
	if got == nil || got.Name != "Bob" {
		t.Error("expected Bob")
	}

	got, _ = store.GetByEmail("nobody@example.com")
	if got != nil {
		t.Error("expected nil for unknown email")
	}
}

func TestUserStore_UpsertBySSO(t *testing.T) {
	db := testDB(t)
	store := NewUserStore(db)
	store.CreateSchema()

	// First login — creates user
	u1, err := store.UpsertBySSO("sub-123", "https://idp.example.com", "alice@example.com", "Alice", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	if u1.Email != "alice@example.com" || u1.RoleID != "viewer" {
		t.Errorf("first upsert: email=%q role=%q", u1.Email, u1.RoleID)
	}

	// Second login — updates name, role
	u2, err := store.UpsertBySSO("sub-123", "https://idp.example.com", "alice@example.com", "Alice Smith", "operator")
	if err != nil {
		t.Fatal(err)
	}
	if u2.ID != u1.ID {
		t.Error("expected same user ID on re-login")
	}
	if u2.Name != "Alice Smith" {
		t.Errorf("name not updated: %q", u2.Name)
	}
	if u2.RoleID != "operator" {
		t.Errorf("role not updated: %q", u2.RoleID)
	}

	// Verify only 1 user exists
	count, _ := store.Count()
	if count != 1 {
		t.Errorf("expected 1 user, got %d", count)
	}
}

func TestUserStore_DuplicateEmail(t *testing.T) {
	db := testDB(t)
	store := NewUserStore(db)
	store.CreateSchema()

	store.Create(&User{Email: "alice@example.com", Name: "Alice"})
	err := store.Create(&User{Email: "alice@example.com", Name: "Alice2"})
	if err == nil {
		t.Error("expected error on duplicate email")
	}
}

// --- SessionStore Tests ---

func TestSessionStore_CreateAndValidate(t *testing.T) {
	db := testDB(t)
	store := NewSessionStore(db, time.Hour)
	defer store.Stop()
	store.CreateSchema()

	token, err := store.Create("user-1", "127.0.0.1", "test-agent")
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 64 {
		t.Errorf("token length = %d, want 64", len(token))
	}

	sess, err := store.Validate(token)
	if err != nil {
		t.Fatal(err)
	}
	if sess == nil {
		t.Fatal("expected session")
	}
	if sess.UserID != "user-1" {
		t.Errorf("user_id = %q, want user-1", sess.UserID)
	}
}

func TestSessionStore_Expired(t *testing.T) {
	db := testDB(t)
	store := NewSessionStore(db, 50*time.Millisecond) // very short TTL
	defer store.Stop()
	store.CreateSchema()

	token, _ := store.Create("user-1", "", "")
	time.Sleep(60 * time.Millisecond)

	sess, _ := store.Validate(token)
	if sess != nil {
		t.Error("expected nil for expired session")
	}
}

func TestSessionStore_Revoke(t *testing.T) {
	db := testDB(t)
	store := NewSessionStore(db, time.Hour)
	defer store.Stop()
	store.CreateSchema()

	token, _ := store.Create("user-1", "", "")
	store.Revoke(token)

	sess, _ := store.Validate(token)
	if sess != nil {
		t.Error("expected nil after revocation")
	}
}

func TestSessionStore_RevokeAllForUser(t *testing.T) {
	db := testDB(t)
	store := NewSessionStore(db, time.Hour)
	defer store.Stop()
	store.CreateSchema()

	t1, _ := store.Create("user-1", "", "")
	t2, _ := store.Create("user-1", "", "")
	store.Create("user-2", "", "")

	store.RevokeAllForUser("user-1")

	if s, _ := store.Validate(t1); s != nil {
		t.Error("t1 should be revoked")
	}
	if s, _ := store.Validate(t2); s != nil {
		t.Error("t2 should be revoked")
	}
}

// --- RoleStore Tests ---

func TestRoleStore_SeedBuiltinRoles(t *testing.T) {
	db := testDB(t)
	store := NewRoleStore(db)
	if err := store.CreateSchema(); err != nil {
		t.Fatal(err)
	}

	roles, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(roles) != 3 {
		t.Fatalf("expected 3 built-in roles, got %d", len(roles))
	}

	admin, _ := store.Get("admin")
	if admin == nil {
		t.Fatal("admin role not found")
	}
	if !admin.HasPermission(PermUserDelete) {
		t.Error("admin should have user:delete")
	}

	viewer, _ := store.Get("viewer")
	if viewer == nil {
		t.Fatal("viewer role not found")
	}
	if viewer.HasPermission(PermUserDelete) {
		t.Error("viewer should NOT have user:delete")
	}
	if !viewer.HasPermission(PermAgentView) {
		t.Error("viewer should have agent:view")
	}
}

func TestRoleStore_CustomRole(t *testing.T) {
	db := testDB(t)
	store := NewRoleStore(db)
	store.CreateSchema()

	role := &Role{
		ID:          "auditor",
		Name:        "Auditor",
		Description: "Audit and compliance only",
		Permissions: []string{PermAuditView, PermComplianceView, PermAgentView},
	}
	if err := store.Create(role); err != nil {
		t.Fatal(err)
	}

	got, _ := store.Get("auditor")
	if got == nil {
		t.Fatal("custom role not found")
	}
	if !got.HasPermission(PermAuditView) {
		t.Error("auditor should have audit:view")
	}
	if got.HasPermission(PermRuleCreate) {
		t.Error("auditor should NOT have rule:create")
	}
}

func TestRoleStore_CannotDeleteBuiltin(t *testing.T) {
	db := testDB(t)
	store := NewRoleStore(db)
	store.CreateSchema()

	err := store.Delete("admin")
	if err == nil {
		t.Error("expected error when deleting built-in role")
	}
}

// --- ClaimMapper Tests ---

func TestClaimMapper_ExactMatch(t *testing.T) {
	mapper := NewClaimMapper(ClaimMappingConfig{
		RoleClaim: "groups",
		Rules: []MappingRule{
			{ClaimValue: "gateway-admins", Role: "admin"},
			{ClaimValue: "gateway-ops", Role: "operator"},
		},
		DefaultRole: "viewer",
	})

	claims := map[string]interface{}{
		"groups": []interface{}{"gateway-ops", "other-group"},
	}
	role := mapper.ResolveRole(claims)
	if role != "operator" {
		t.Errorf("role = %q, want operator", role)
	}
}

func TestClaimMapper_WildcardMatch(t *testing.T) {
	mapper := NewClaimMapper(ClaimMappingConfig{
		RoleClaim: "groups",
		Rules: []MappingRule{
			{ClaimValue: "gateway-*", Role: "operator"},
		},
		DefaultRole: "viewer",
	})

	claims := map[string]interface{}{"groups": "gateway-anything"}
	role := mapper.ResolveRole(claims)
	if role != "operator" {
		t.Errorf("role = %q, want operator", role)
	}
}

func TestClaimMapper_NoMatch(t *testing.T) {
	mapper := NewClaimMapper(ClaimMappingConfig{
		RoleClaim: "groups",
		Rules: []MappingRule{
			{ClaimValue: "admins", Role: "admin"},
		},
		DefaultRole: "viewer",
	})

	claims := map[string]interface{}{"groups": []interface{}{"users"}}
	role := mapper.ResolveRole(claims)
	if role != "viewer" {
		t.Errorf("role = %q, want viewer (default)", role)
	}
}

func TestClaimMapper_NoClaim(t *testing.T) {
	mapper := NewClaimMapper(ClaimMappingConfig{
		RoleClaim:   "groups",
		Rules:       []MappingRule{{ClaimValue: "x", Role: "admin"}},
		DefaultRole: "viewer",
	})

	role := mapper.ResolveRole(map[string]interface{}{"email": "test@test.com"})
	if role != "viewer" {
		t.Errorf("role = %q, want viewer (claim missing)", role)
	}
}

func TestClaimMapper_StringClaim(t *testing.T) {
	mapper := NewClaimMapper(ClaimMappingConfig{
		RoleClaim:   "role",
		Rules:       []MappingRule{{ClaimValue: "admin", Role: "admin"}},
		DefaultRole: "viewer",
	})

	role := mapper.ResolveRole(map[string]interface{}{"role": "admin"})
	if role != "admin" {
		t.Errorf("role = %q, want admin", role)
	}
}

// --- License Tests ---

func TestLicenseManager_NoLicense(t *testing.T) {
	lm := NewLicenseManager("", "", nil)
	if lm.IsEnterprise() {
		t.Error("expected OSS mode without license")
	}
	if lm.HasFeature("sso") {
		t.Error("expected no features without license")
	}
	status := lm.Status()
	if status.Valid {
		t.Error("expected invalid status")
	}
	if status.Tier != "oss" {
		t.Errorf("tier = %q, want oss", status.Tier)
	}
}

func TestLicenseManager_CheckLimit_NoLicense(t *testing.T) {
	lm := NewLicenseManager("", "", nil)
	// OSS mode has no limits
	if err := lm.CheckLimit("agents", 9999); err != nil {
		t.Errorf("unexpected limit error in OSS mode: %v", err)
	}
}

func TestOIDCProvider_GenerateCodeChallenge(t *testing.T) {
	verifier := "test-verifier-string"
	challenge := generateCodeChallenge(verifier)
	if challenge == "" {
		t.Error("expected non-empty code challenge")
	}
	// S256: challenge = base64url(sha256(verifier))
	if len(challenge) < 20 {
		t.Errorf("challenge too short: %d chars", len(challenge))
	}
}

func TestOIDCProvider_ExtractClaims(t *testing.T) {
	p := &OIDCProvider{config: OIDCConfig{Issuer: "https://test.example.com"}}

	// Build a minimal JWT (no signature verification in ExtractClaims)
	header := "eyJhbGciOiJSUzI1NiJ9" // {"alg":"RS256"}
	// payload: {"sub":"user-123","email":"test@example.com","name":"Test User","iss":"https://test.example.com","groups":["admins","users"]}
	payload := "eyJzdWIiOiJ1c2VyLTEyMyIsImVtYWlsIjoidGVzdEBleGFtcGxlLmNvbSIsIm5hbWUiOiJUZXN0IFVzZXIiLCJpc3MiOiJodHRwczovL3Rlc3QuZXhhbXBsZS5jb20iLCJncm91cHMiOlsiYWRtaW5zIiwidXNlcnMiXX0"
	sig := "fake-signature"
	token := header + "." + payload + "." + sig

	claims, err := p.ExtractClaims(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-123" {
		t.Errorf("subject = %q, want user-123", claims.Subject)
	}
	if claims.Email != "test@example.com" {
		t.Errorf("email = %q", claims.Email)
	}
	if claims.Name != "Test User" {
		t.Errorf("name = %q", claims.Name)
	}
	if len(claims.Groups) != 2 {
		t.Errorf("groups = %v, want 2 groups", claims.Groups)
	}
}
