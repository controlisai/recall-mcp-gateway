package auth

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// Permission constants — 26 permissions across 8 resource categories.
const (
	PermAgentView    = "agent:view"
	PermAgentCreate  = "agent:create"
	PermAgentUpdate  = "agent:update"
	PermAgentDelete  = "agent:delete"
	PermServerView   = "server:view"
	PermServerCreate = "server:create"
	PermServerUpdate = "server:update"
	PermServerDelete = "server:delete"
	PermRuleView     = "rule:view"
	PermRuleCreate   = "rule:create"
	PermRuleUpdate   = "rule:update"
	PermRuleDelete   = "rule:delete"
	PermModelView    = "model:view"
	PermModelCreate  = "model:create"
	PermModelUpdate  = "model:update"
	PermModelDelete  = "model:delete"
	PermAuditView    = "audit:view"
	PermAuditDelete  = "audit:delete"
	PermComplianceView = "compliance:view"
	PermUserView     = "user:view"
	PermUserCreate   = "user:create"
	PermUserUpdate   = "user:update"
	PermUserDelete   = "user:delete"
	PermSettingsView   = "settings:view"
	PermSettingsUpdate = "settings:update"
)

// AllPermissions is the complete set of 25 permissions.
var AllPermissions = []string{
	PermAgentView, PermAgentCreate, PermAgentUpdate, PermAgentDelete,
	PermServerView, PermServerCreate, PermServerUpdate, PermServerDelete,
	PermRuleView, PermRuleCreate, PermRuleUpdate, PermRuleDelete,
	PermModelView, PermModelCreate, PermModelUpdate, PermModelDelete,
	PermAuditView, PermAuditDelete,
	PermComplianceView,
	PermUserView, PermUserCreate, PermUserUpdate, PermUserDelete,
	PermSettingsView, PermSettingsUpdate,
}

// Role represents a named set of permissions.
type Role struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Permissions []string `json:"permissions"`
	IsBuiltin   bool     `json:"is_builtin"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// HasPermission checks if the role includes a specific permission.
func (r *Role) HasPermission(perm string) bool {
	for _, p := range r.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

// BuiltinRoles returns the 3 default roles seeded on first startup.
func BuiltinRoles() []Role {
	now := time.Now().UTC()
	return []Role{
		{
			ID: "admin", Name: "Admin", Description: "Full access to all gateway features",
			Permissions: AllPermissions, IsBuiltin: true, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "operator", Name: "Operator", Description: "Manage agents, servers, and rules. View everything.",
			Permissions: []string{
				PermAgentView, PermAgentCreate, PermAgentUpdate, PermAgentDelete,
				PermServerView, PermServerCreate, PermServerUpdate, PermServerDelete,
				PermRuleView, PermRuleCreate, PermRuleUpdate, PermRuleDelete,
				PermModelView, PermAuditView, PermComplianceView, PermSettingsView,
			},
			IsBuiltin: true, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: "viewer", Name: "Viewer", Description: "Read-only dashboard access",
			Permissions: []string{
				PermAgentView, PermServerView, PermRuleView, PermModelView,
				PermAuditView, PermComplianceView,
			},
			IsBuiltin: true, CreatedAt: now, UpdatedAt: now,
		},
	}
}

// RoleStore provides CRUD operations for roles.
type RoleStore struct {
	db *sql.DB
}

// NewRoleStore creates a role store.
func NewRoleStore(db *sql.DB) *RoleStore {
	return &RoleStore{db: db}
}

// CreateSchema creates the roles table and seeds built-in roles.
func (s *RoleStore) CreateSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS roles (
			id          TEXT PRIMARY KEY,
			name        TEXT NOT NULL,
			description TEXT DEFAULT '',
			permissions TEXT NOT NULL DEFAULT '[]',
			is_builtin  INTEGER NOT NULL DEFAULT 0,
			created_at  TEXT NOT NULL,
			updated_at  TEXT NOT NULL
		);
	`)
	if err != nil {
		return err
	}
	return s.seedBuiltinRoles()
}

func (s *RoleStore) seedBuiltinRoles() error {
	for _, role := range BuiltinRoles() {
		permsJSON, _ := json.Marshal(role.Permissions)
		_, err := s.db.Exec(`
			INSERT OR IGNORE INTO roles (id, name, description, permissions, is_builtin, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?)`,
			role.ID, role.Name, role.Description, string(permsJSON),
			formatTime(role.CreatedAt), formatTime(role.UpdatedAt),
		)
		if err != nil {
			return fmt.Errorf("seed role %s: %w", role.ID, err)
		}
	}
	return nil
}

// Get returns a role by ID.
func (s *RoleStore) Get(id string) (*Role, error) {
	var role Role
	var permsJSON, createdAt, updatedAt string
	var isBuiltin int
	err := s.db.QueryRow("SELECT id, name, description, permissions, is_builtin, created_at, updated_at FROM roles WHERE id = ?", id).
		Scan(&role.ID, &role.Name, &role.Description, &permsJSON, &isBuiltin, &createdAt, &updatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(permsJSON), &role.Permissions)
	role.IsBuiltin = isBuiltin == 1
	role.CreatedAt = parseTime(createdAt)
	role.UpdatedAt = parseTime(updatedAt)
	return &role, nil
}

// List returns all roles.
func (s *RoleStore) List() ([]Role, error) {
	rows, err := s.db.Query("SELECT id, name, description, permissions, is_builtin, created_at, updated_at FROM roles ORDER BY is_builtin DESC, name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var roles []Role
	for rows.Next() {
		var role Role
		var permsJSON, createdAt, updatedAt string
		var isBuiltin int
		if err := rows.Scan(&role.ID, &role.Name, &role.Description, &permsJSON, &isBuiltin, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(permsJSON), &role.Permissions)
		role.IsBuiltin = isBuiltin == 1
		role.CreatedAt = parseTime(createdAt)
		role.UpdatedAt = parseTime(updatedAt)
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

// Create inserts a custom role.
func (s *RoleStore) Create(role *Role) error {
	permsJSON, _ := json.Marshal(role.Permissions)
	now := time.Now().UTC()
	role.CreatedAt = now
	role.UpdatedAt = now
	_, err := s.db.Exec(`
		INSERT INTO roles (id, name, description, permissions, is_builtin, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, ?, ?)`,
		role.ID, role.Name, role.Description, string(permsJSON),
		formatTime(role.CreatedAt), formatTime(role.UpdatedAt),
	)
	return err
}

// Update modifies a role's permissions (built-in roles can be customized).
func (s *RoleStore) Update(role *Role) error {
	permsJSON, _ := json.Marshal(role.Permissions)
	role.UpdatedAt = time.Now().UTC()
	_, err := s.db.Exec("UPDATE roles SET name = ?, description = ?, permissions = ?, updated_at = ? WHERE id = ?",
		role.Name, role.Description, string(permsJSON), formatTime(role.UpdatedAt), role.ID)
	return err
}

// Delete removes a custom role. Built-in roles cannot be deleted.
func (s *RoleStore) Delete(id string) error {
	result, err := s.db.Exec("DELETE FROM roles WHERE id = ? AND is_builtin = 0", id)
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return fmt.Errorf("role %q is built-in and cannot be deleted", id)
	}
	return nil
}

// --- RBAC Enforcer ---

type contextKey string

const userContextKey contextKey = "auth_user"

// UserFromContext retrieves the authenticated user from the request context.
func UserFromContext(ctx context.Context) *User {
	if u, ok := ctx.Value(userContextKey).(*User); ok {
		return u
	}
	return nil
}

// WithUser stores the authenticated user in the request context.
func WithUser(ctx context.Context, user *User) context.Context {
	return context.WithValue(ctx, userContextKey, user)
}

// RBACEnforcer provides middleware for permission-based access control.
type RBACEnforcer struct {
	roleStore    *RoleStore
	userStore    *UserStore
	sessionStore *SessionStore
	adminKey     string // bypass key for scripts/automation
}

// NewRBACEnforcer creates an RBAC enforcer.
func NewRBACEnforcer(roleStore *RoleStore, userStore *UserStore, sessionStore *SessionStore, adminKey string) *RBACEnforcer {
	return &RBACEnforcer{
		roleStore:    roleStore,
		userStore:    userStore,
		sessionStore: sessionStore,
		adminKey:     adminKey,
	}
}

// RequirePermission returns middleware that checks the user has the given permission.
func (e *RBACEnforcer) RequirePermission(permission string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := e.resolveUser(r)
		if err != nil {
			slog.Debug("RBAC auth failed", "error", err, "path", r.URL.Path)
			http.Error(w, `{"error":"authentication required"}`, http.StatusUnauthorized)
			return
		}

		if user == nil {
			// No auth configured or admin key used — allow through
			next.ServeHTTP(w, r)
			return
		}

		role, err := e.roleStore.Get(user.RoleID)
		if err != nil || role == nil {
			http.Error(w, `{"error":"role not found"}`, http.StatusForbidden)
			return
		}

		if !role.HasPermission(permission) {
			slog.Debug("RBAC permission denied", "user", user.Email, "role", user.RoleID, "required", permission)
			http.Error(w, fmt.Sprintf(`{"error":"permission denied","required":"%s"}`, permission), http.StatusForbidden)
			return
		}

		// Store user in context for downstream handlers
		ctx := WithUser(r.Context(), user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// resolveUser determines the authenticated user from the request.
// Returns nil (no error) when no auth is configured (backward compat: all open).
// Returns nil (no error) when admin key is used (bypass).
func (e *RBACEnforcer) resolveUser(r *http.Request) (*User, error) {
	// Check admin key bypass first (constant-time comparison)
	if e.adminKey != "" {
		key := r.Header.Get("X-Recall-Key")
		if subtle.ConstantTimeCompare([]byte(key), []byte(e.adminKey)) == 1 {
			return nil, nil // admin key bypass — allow everything
		}
	}

	// Check session cookie
	if e.sessionStore != nil {
		sess, err := e.sessionStore.ValidateFromRequest(r)
		if err != nil {
			return nil, err
		}
		if sess != nil {
			e.sessionStore.Touch(sess.Token)
			user, err := e.userStore.GetByID(sess.UserID)
			if err != nil {
				return nil, err
			}
			if user == nil || user.Status != "active" {
				return nil, fmt.Errorf("user not found or inactive")
			}
			return user, nil
		}
	}

	// No admin key match, no valid session
	// If no admin key is configured at all, allow through (no auth mode)
	if e.adminKey == "" {
		return nil, nil
	}

	return nil, fmt.Errorf("no valid session or admin key")
}

// --- Team Scope Middleware (Phase 2) ---

type teamScopeKeyType string

const teamScopeCtxKey teamScopeKeyType = "team_scope"

// TeamScopeFromContext retrieves the team IDs for data scoping from the request context.
// Returns nil (admin: no filter) or a list of team IDs (scoped user).
func TeamScopeFromContext(ctx context.Context) []string {
	if ids, ok := ctx.Value(teamScopeCtxKey).([]string); ok {
		return ids
	}
	return nil // admin — no team filter
}

// WithTeamScope returns middleware that resolves the user's team membership
// and stores it in the request context for downstream data scoping.
// Admin users (admin role or admin key) get empty teamIDs (see all data).
// Other users get their team memberships.
func (e *RBACEnforcer) WithTeamScope(teamStore *TeamStore, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := e.resolveUser(r)
		if err != nil {
			// Not authenticated — let downstream handle it
			next.ServeHTTP(w, r)
			return
		}

		if user == nil {
			// Admin key bypass or no auth configured — admin sees all
			ctx := context.WithValue(r.Context(), teamScopeCtxKey, []string(nil))
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		if user.RoleID == "admin" {
			// Admin role — see all data
			ctx := context.WithValue(r.Context(), teamScopeCtxKey, []string(nil))
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// Non-admin user — scope to their teams
		teamIDs, err := teamStore.GetTeamIDsForUser(user.ID)
		if err != nil {
			slog.Warn("failed to get team IDs for user", "user", user.ID, "error", err)
			teamIDs = []string{} // empty = sees nothing (safe default)
		}
		if len(teamIDs) == 0 {
			teamIDs = []string{} // explicit empty slice, not nil (nil = admin)
		}

		ctx := context.WithValue(r.Context(), teamScopeCtxKey, teamIDs)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// AuthMeHandler returns the current user's identity and permissions.
func AuthMeHandler(userStore *UserStore, roleStore *RoleStore, sessionStore *SessionStore, adminKey string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Admin key check
		if adminKey != "" {
			key := r.Header.Get("X-Recall-Key")
			if key == adminKey {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{
					"user":        map[string]string{"id": "admin", "email": "admin@local", "name": "Admin"},
					"role":        map[string]string{"id": "admin", "name": "Admin"},
					"permissions": AllPermissions,
					"auth_method": "admin_key",
				})
				return
			}
		}

		// Session check
		if sessionStore != nil {
			sess, err := sessionStore.ValidateFromRequest(r)
			if err != nil || sess == nil {
				http.Error(w, `{"error":"not authenticated"}`, http.StatusUnauthorized)
				return
			}

			user, err := userStore.GetByID(sess.UserID)
			if err != nil || user == nil {
				http.Error(w, `{"error":"user not found"}`, http.StatusUnauthorized)
				return
			}

			role, _ := roleStore.Get(user.RoleID)
			var perms []string
			if role != nil {
				perms = role.Permissions
			}

			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{
				"user":        user,
				"role":        role,
				"permissions": perms,
				"auth_method": "session",
			})
			return
		}

		http.Error(w, `{"error":"not authenticated"}`, http.StatusUnauthorized)
	})
}
