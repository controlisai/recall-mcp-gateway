package auth

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// User represents a gateway user identity.
type User struct {
	ID         string    `json:"id"`
	Email      string    `json:"email"`
	Name       string    `json:"name"`
	RoleID     string    `json:"role_id"`
	Status     string    `json:"status"` // active, suspended, deactivated
	SSOSubject string    `json:"sso_subject,omitempty"`
	SSOIssuer  string    `json:"sso_issuer,omitempty"`
	LastLogin  time.Time `json:"last_login,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// UserStore provides CRUD operations for gateway users.
type UserStore struct {
	db *sql.DB
}

// NewUserStore creates a user store backed by the given database.
func NewUserStore(db *sql.DB) *UserStore {
	return &UserStore{db: db}
}

// CreateSchema creates the users table if it doesn't exist.
func (s *UserStore) CreateSchema() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS users (
			id          TEXT PRIMARY KEY,
			email       TEXT NOT NULL UNIQUE,
			name        TEXT NOT NULL DEFAULT '',
			role_id     TEXT NOT NULL DEFAULT 'viewer',
			status      TEXT NOT NULL DEFAULT 'active',
			sso_subject TEXT DEFAULT '',
			sso_issuer  TEXT DEFAULT '',
			last_login  TEXT DEFAULT '',
			created_at  TEXT NOT NULL,
			updated_at  TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
		CREATE INDEX IF NOT EXISTS idx_users_sso ON users(sso_subject, sso_issuer);
	`)
	return err
}

// Create inserts a new user. Generates ID if empty.
func (s *UserStore) Create(user *User) error {
	if user.ID == "" {
		user.ID = uuid.New().String()
	}
	now := time.Now().UTC()
	user.CreatedAt = now
	user.UpdatedAt = now
	if user.Status == "" {
		user.Status = "active"
	}
	if user.RoleID == "" {
		user.RoleID = "viewer"
	}

	_, err := s.db.Exec(`
		INSERT INTO users (id, email, name, role_id, status, sso_subject, sso_issuer, last_login, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Email, user.Name, user.RoleID, user.Status,
		user.SSOSubject, user.SSOIssuer, formatTime(user.LastLogin),
		formatTime(user.CreatedAt), formatTime(user.UpdatedAt),
	)
	return err
}

// GetByID returns a user by ID, or nil if not found.
func (s *UserStore) GetByID(id string) (*User, error) {
	return s.scanOne("SELECT id, email, name, role_id, status, sso_subject, sso_issuer, last_login, created_at, updated_at FROM users WHERE id = ?", id)
}

// GetByEmail returns a user by email, or nil if not found.
func (s *UserStore) GetByEmail(email string) (*User, error) {
	return s.scanOne("SELECT id, email, name, role_id, status, sso_subject, sso_issuer, last_login, created_at, updated_at FROM users WHERE email = ?", email)
}

// GetBySSO returns a user by SSO subject+issuer, or nil if not found.
func (s *UserStore) GetBySSO(subject, issuer string) (*User, error) {
	return s.scanOne("SELECT id, email, name, role_id, status, sso_subject, sso_issuer, last_login, created_at, updated_at FROM users WHERE sso_subject = ? AND sso_issuer = ?", subject, issuer)
}

// Update modifies an existing user's mutable fields.
func (s *UserStore) Update(user *User) error {
	user.UpdatedAt = time.Now().UTC()
	_, err := s.db.Exec(`
		UPDATE users SET email = ?, name = ?, role_id = ?, status = ?,
			sso_subject = ?, sso_issuer = ?, last_login = ?, updated_at = ?
		WHERE id = ?`,
		user.Email, user.Name, user.RoleID, user.Status,
		user.SSOSubject, user.SSOIssuer, formatTime(user.LastLogin),
		formatTime(user.UpdatedAt), user.ID,
	)
	return err
}

// UpdateLastLogin sets the last_login timestamp for a user.
func (s *UserStore) UpdateLastLogin(id string) error {
	now := formatTime(time.Now().UTC())
	_, err := s.db.Exec("UPDATE users SET last_login = ?, updated_at = ? WHERE id = ?", now, now, id)
	return err
}

// List returns all users.
func (s *UserStore) List() ([]*User, error) {
	rows, err := s.db.Query("SELECT id, email, name, role_id, status, sso_subject, sso_issuer, last_login, created_at, updated_at FROM users ORDER BY created_at")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// Delete removes a user by ID.
func (s *UserStore) Delete(id string) error {
	_, err := s.db.Exec("DELETE FROM users WHERE id = ?", id)
	return err
}

// Count returns the number of users.
func (s *UserStore) Count() (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	return count, err
}

// UpsertBySSO creates or updates a user based on SSO subject+issuer.
// Used during OIDC callback — creates on first login, updates name/email on subsequent.
func (s *UserStore) UpsertBySSO(subject, issuer, email, name, roleID string) (*User, error) {
	existing, err := s.GetBySSO(subject, issuer)
	if err != nil {
		return nil, fmt.Errorf("lookup: %w", err)
	}

	if existing != nil {
		// Update mutable fields
		existing.Email = email
		existing.Name = name
		if roleID != "" {
			existing.RoleID = roleID
		}
		existing.LastLogin = time.Now().UTC()
		if err := s.Update(existing); err != nil {
			return nil, fmt.Errorf("update: %w", err)
		}
		return existing, nil
	}

	// Create new user
	user := &User{
		Email:      email,
		Name:       name,
		RoleID:     roleID,
		Status:     "active",
		SSOSubject: subject,
		SSOIssuer:  issuer,
		LastLogin:  time.Now().UTC(),
	}
	if user.RoleID == "" {
		user.RoleID = "viewer"
	}
	if err := s.Create(user); err != nil {
		return nil, fmt.Errorf("create: %w", err)
	}
	return user, nil
}

func (s *UserStore) scanOne(query string, args ...any) (*User, error) {
	row := s.db.QueryRow(query, args...)
	u, err := scanUserRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return u, err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(rows *sql.Rows) (*User, error) {
	var u User
	var lastLogin, createdAt, updatedAt string
	err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.RoleID, &u.Status,
		&u.SSOSubject, &u.SSOIssuer, &lastLogin, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	u.LastLogin = parseTime(lastLogin)
	u.CreatedAt = parseTime(createdAt)
	u.UpdatedAt = parseTime(updatedAt)
	return &u, nil
}

func scanUserRow(row *sql.Row) (*User, error) {
	var u User
	var lastLogin, createdAt, updatedAt string
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.RoleID, &u.Status,
		&u.SSOSubject, &u.SSOIssuer, &lastLogin, &createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	u.LastLogin = parseTime(lastLogin)
	u.CreatedAt = parseTime(createdAt)
	u.UpdatedAt = parseTime(updatedAt)
	return &u, nil
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, s)
	return t
}
