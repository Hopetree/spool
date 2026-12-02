package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Hopetree/spool/internal/auth"
	"github.com/Hopetree/spool/internal/store"
)

// Token errors returned by the token service.
var (
	ErrUnauthorized  = errors.New("invalid or expired MCP token")
	ErrTokenNotFound = errors.New("MCP token not found")
)

// ValidationError marks invalid token input.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(msg string) error { return &ValidationError{Message: msg} }

// Token is the public view of an MCP access token. The plaintext token is only
// returned once, when it is created.
type Token struct {
	ID             string   `json:"id"`
	UserID         string   `json:"user_id"`
	Username       string   `json:"username"`
	DisplayName    string   `json:"display_name"`
	Name           string   `json:"name"`
	Scopes         []string `json:"scopes"`
	CreatedAt      int64    `json:"created_at"`
	ExpiresAt      *int64   `json:"expires_at"`
	LastUsedAt     *int64   `json:"last_used_at"`
	LastUsedIP     string   `json:"last_used_ip"`
	LastUsedClient string   `json:"last_used_client"`
	Revoked        bool     `json:"revoked"`
}

// TokenInput carries create-token fields.
type TokenInput struct {
	Name          string
	UserID        string
	Scopes        []string
	ExpiresInDays int
}

// AuthInfo is the resolved identity of one MCP request.
type AuthInfo struct {
	User      auth.User
	TokenID   string
	TokenName string
	Scopes    map[string]bool
}

type tokenRow struct {
	ID                 string         `db:"id"`
	UserID             string         `db:"user_id"`
	Username           string         `db:"username"`
	DisplayName        string         `db:"display_name"`
	Role               string         `db:"role"`
	Name               string         `db:"name"`
	ScopesJSON         string         `db:"scopes_json"`
	CreatedAt          int64          `db:"created_at"`
	ExpiresAt          *int64         `db:"expires_at"`
	LastUsedAt         *int64         `db:"last_used_at"`
	LastUsedIP         sql.NullString `db:"last_used_ip"`
	LastUsedClient     sql.NullString `db:"last_used_client"`
	RevokedAt          *int64         `db:"revoked_at"`
	Enabled            bool           `db:"enabled"`
	MustChangePassword bool           `db:"must_change_password"`
}

func (r tokenRow) view() Token {
	scopes := parseScopes(r.ScopesJSON)
	return Token{
		ID: r.ID, UserID: r.UserID, Username: r.Username, DisplayName: r.DisplayName,
		Name: r.Name, Scopes: scopes, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt,
		LastUsedAt: r.LastUsedAt, LastUsedIP: r.LastUsedIP.String,
		LastUsedClient: r.LastUsedClient.String, Revoked: r.RevokedAt != nil,
	}
}

func parseScopes(raw string) []string {
	scopes := []string{}
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &scopes)
	}
	if scopes == nil {
		scopes = []string{}
	}
	return scopes
}

var allowedScopes = map[string]bool{"read": true, "execute": true, "admin": true}

func normalizeScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return []string{"read"}, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(scopes))
	for _, raw := range scopes {
		scope := strings.TrimSpace(raw)
		if !allowedScopes[scope] {
			return nil, invalid("权限必须是 read、execute 或 admin")
		}
		if seen[scope] {
			continue
		}
		seen[scope] = true
		out = append(out, scope)
	}
	return out, nil
}

const tokenSelect = `SELECT t.id, t.user_id, u.username, u.display_name, u.role, t.name, t.scopes_json,
	t.created_at, t.expires_at, t.last_used_at, t.last_used_ip, t.last_used_client, t.revoked_at,
	u.enabled, u.must_change_password
	FROM mcp_tokens t JOIN users u ON u.id = t.user_id`

// CreateToken creates a token and returns its plaintext exactly once.
func (s *Service) CreateToken(ctx context.Context, in TokenInput, actorID string) (*Token, string, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 64 {
		return nil, "", invalid("Token 名称不能为空且不能超过 64 个字符")
	}
	scopes, err := normalizeScopes(in.Scopes)
	if err != nil {
		return nil, "", err
	}
	if in.UserID == "" {
		in.UserID = actorID
	}
	var user struct {
		ID                 string `db:"id"`
		Enabled            bool   `db:"enabled"`
		MustChangePassword bool   `db:"must_change_password"`
	}
	err = s.db.GetContext(ctx, &user, `SELECT id, enabled, must_change_password FROM users WHERE id = ?`, in.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", invalid("Token 所属用户不存在")
	}
	if err != nil {
		return nil, "", fmt.Errorf("load token user: %w", err)
	}
	if !user.Enabled {
		return nil, "", invalid("Token 所属用户已停用")
	}
	if user.MustChangePassword {
		return nil, "", invalid("Token 所属用户还未修改初始密码")
	}
	if in.ExpiresInDays < 0 || in.ExpiresInDays > 3650 {
		return nil, "", invalid("有效期必须在 0-3650 天之间")
	}
	var expiresAt *int64
	if in.ExpiresInDays > 0 {
		ts := s.now().Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour).UnixMilli()
		expiresAt = &ts
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", fmt.Errorf("generate token: %w", err)
	}
	plaintext := "spool_mcp_" + base64.RawURLEncoding.EncodeToString(raw)
	hash := tokenHash(plaintext)
	scopesJSON, _ := json.Marshal(scopes)
	id := store.NewULID()
	_, err = s.db.ExecContext(ctx, `INSERT INTO mcp_tokens
		(id, user_id, name, token_hash, scopes_json, created_by, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.UserID, in.Name, hash, string(scopesJSON), actorID, s.now().UnixMilli(), expiresAt)
	if err != nil {
		return nil, "", fmt.Errorf("insert MCP token: %w", err)
	}
	token, err := s.Token(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return token, plaintext, nil
}

func tokenHash(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// Token returns one token by ID.
func (s *Service) Token(ctx context.Context, id string) (*Token, error) {
	var row tokenRow
	err := s.db.GetContext(ctx, &row, tokenSelect+` WHERE t.id = ?`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTokenNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get MCP token: %w", err)
	}
	t := row.view()
	return &t, nil
}

// ListTokens returns all tokens, newest first.
func (s *Service) ListTokens(ctx context.Context) ([]Token, error) {
	rows := []tokenRow{}
	if err := s.db.SelectContext(ctx, &rows, tokenSelect+` ORDER BY t.created_at DESC`); err != nil {
		return nil, fmt.Errorf("list MCP tokens: %w", err)
	}
	out := make([]Token, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.view())
	}
	return out, nil
}

// TokenUpdateInput carries editable token metadata. A nil ExpiresAt means the
// token never expires.
type TokenUpdateInput struct {
	Name      string
	Scopes    []string
	ExpiresAt *int64
}

// UpdateToken edits name, scopes and expiry without changing the token secret.
func (s *Service) UpdateToken(ctx context.Context, id string, in TokenUpdateInput) (*Token, error) {
	current, err := s.Token(ctx, id)
	if err != nil {
		return nil, err
	}
	if current.Revoked {
		return nil, invalid("已吊销的 Token 不能编辑")
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 64 {
		return nil, invalid("Token 名称不能为空且不能超过 64 个字符")
	}
	scopes, err := normalizeScopes(in.Scopes)
	if err != nil {
		return nil, err
	}
	if in.ExpiresAt != nil && *in.ExpiresAt <= s.now().UnixMilli() {
		return nil, invalid("有效期必须晚于当前时间")
	}
	scopesJSON, _ := json.Marshal(scopes)
	res, err := s.db.ExecContext(ctx, `UPDATE mcp_tokens
		SET name = ?, scopes_json = ?, expires_at = ? WHERE id = ? AND revoked_at IS NULL`,
		in.Name, string(scopesJSON), in.ExpiresAt, id)
	if err != nil {
		return nil, fmt.Errorf("update MCP token: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, invalid("已吊销的 Token 不能编辑")
	}
	return s.Token(ctx, id)
}

// RotateToken replaces the token secret and returns the new plaintext once.
func (s *Service) RotateToken(ctx context.Context, id string) (*Token, string, error) {
	current, err := s.Token(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if current.Revoked {
		return nil, "", invalid("已吊销的 Token 不能轮换")
	}
	if current.ExpiresAt != nil && *current.ExpiresAt <= s.now().UnixMilli() {
		return nil, "", invalid("Token 已过期，请先编辑有效期")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", fmt.Errorf("generate token: %w", err)
	}
	plaintext := "spool_mcp_" + base64.RawURLEncoding.EncodeToString(raw)
	res, err := s.db.ExecContext(ctx, `UPDATE mcp_tokens
		SET token_hash = ?, last_used_at = NULL, last_used_ip = '', last_used_client = ''
		WHERE id = ? AND revoked_at IS NULL`, tokenHash(plaintext), id)
	if err != nil {
		return nil, "", fmt.Errorf("rotate MCP token: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, "", invalid("已吊销的 Token 不能轮换")
	}
	token, err := s.Token(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return token, plaintext, nil
}

// DeleteToken removes a token record. Deleting an active token invalidates it
// immediately; revoked tokens can be removed for cleanup.
func (s *Service) DeleteToken(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM mcp_tokens WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete MCP token: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrTokenNotFound
	}
	return nil
}

// RevokeToken disables a token. Revocation is idempotent.
func (s *Service) RevokeToken(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE mcp_tokens SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ?`,
		s.now().UnixMilli(), id)
	if err != nil {
		return fmt.Errorf("revoke MCP token: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrTokenNotFound
	}
	return nil
}

// Authenticate resolves a Bearer token and updates its last-used metadata.
func (s *Service) Authenticate(ctx context.Context, plaintext, ip, client string) (*AuthInfo, error) {
	plaintext = strings.TrimSpace(plaintext)
	if !strings.HasPrefix(plaintext, "spool_mcp_") || len(plaintext) < 20 {
		return nil, ErrUnauthorized
	}
	var row tokenRow
	err := s.db.GetContext(ctx, &row, tokenSelect+` WHERE t.token_hash = ?`, tokenHash(plaintext))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUnauthorized
	}
	if err != nil {
		return nil, fmt.Errorf("authenticate MCP token: %w", err)
	}
	now := s.now().UnixMilli()
	if row.RevokedAt != nil || !row.Enabled || row.MustChangePassword {
		return nil, ErrUnauthorized
	}
	if row.ExpiresAt != nil && now > *row.ExpiresAt {
		return nil, ErrUnauthorized
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE mcp_tokens
		SET last_used_at = ?, last_used_ip = ?, last_used_client = ? WHERE id = ?`,
		now, ip, client, row.ID); err != nil {
		return nil, fmt.Errorf("update MCP token usage: %w", err)
	}
	scopes := map[string]bool{}
	for _, scope := range parseScopes(row.ScopesJSON) {
		scopes[scope] = true
	}
	return &AuthInfo{
		User: auth.User{
			ID: row.UserID, Username: row.Username, DisplayName: row.DisplayName,
			Role: row.Role, Enabled: row.Enabled,
		},
		TokenID: row.ID, TokenName: row.Name, Scopes: scopes,
	}, nil
}
