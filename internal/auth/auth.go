package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrNotAllowed         = errors.New("account is not allowed")
	ErrNoAuth             = errors.New("no authentication provided")
)

type AuthMode string

const (
	AuthModeNone   AuthMode = "none"
	AuthModeBasic  AuthMode = "basic"
	AuthModeToken  AuthMode = "token"
	AuthModeGoogle AuthMode = "google"
)

type User struct {
	ID       string    `json:"id"`
	Email    string    `json:"email"`
	Name     string    `json:"name"`
	Picture  string    `json:"picture,omitempty"`
	Provider string    `json:"provider"`
	CreateAt time.Time `json:"created_at"`
}

type Token struct {
	Value     string    `json:"value"`
	UserID    string    `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
	// GoogleToken is the Google OAuth access token tied to this session, used
	// for Google API calls (e.g. Calendar). Empty if not a Google login.
	GoogleToken  string    `json:"-"`
	GoogleExpiry time.Time `json:"-"`
}

type Manager struct {
	mode          AuthMode
	basicUsername string
	basicPassword string
	tokens        map[string]*Token
	tokenMu       sync.RWMutex
	googleConfig  *GoogleConfig
}

type Config struct {
	Mode          AuthMode
	BasicUsername string
	BasicPassword string
	GoogleConfig  *GoogleConfig
}

func NewManager(cfg *Config) *Manager {
	m := &Manager{
		mode:          cfg.Mode,
		basicUsername: cfg.BasicUsername,
		basicPassword: cfg.BasicPassword,
		tokens:        make(map[string]*Token),
		googleConfig:  cfg.GoogleConfig,
	}

	// Start token cleanup goroutine
	go m.cleanupExpiredTokens()

	return m
}

// IsEnabled returns true if authentication is enabled
func (m *Manager) IsEnabled() bool {
	return m.mode != AuthModeNone
}

// GetMode returns the current authentication mode
func (m *Manager) GetMode() AuthMode {
	return m.mode
}

// Authenticate validates credentials and returns a user
func (m *Manager) Authenticate(r *http.Request) (*User, error) {
	if m.mode == AuthModeNone {
		return &User{
			ID:       "anonymous",
			Email:    "anonymous@localhost",
			Name:     "Anonymous",
			Provider: "none",
			CreateAt: time.Now(),
		}, nil
	}

	// Check for Bearer token first
	if token := extractBearerToken(r); token != "" {
		return m.authenticateToken(token)
	}

	// Check for token in session cookie (browser flow)
	if c, err := r.Cookie("auth_token"); err == nil && c.Value != "" {
		return m.authenticateToken(c.Value)
	}

	// Check for Basic auth
	if username, password, ok := r.BasicAuth(); ok {
		return m.AuthenticateBasic(username, password)
	}

	return nil, ErrNoAuth
}

// authenticateBasic validates basic auth credentials
func (m *Manager) AuthenticateBasic(username, password string) (*User, error) {
	if m.mode != AuthModeBasic || m.basicPassword == "" {
		return nil, ErrInvalidCredentials
	}

	// Constant time comparison to prevent timing attacks
	usernameMatch := subtle.ConstantTimeCompare([]byte(username), []byte(m.basicUsername)) == 1
	passwordMatch := subtle.ConstantTimeCompare([]byte(password), []byte(m.basicPassword)) == 1

	if !usernameMatch || !passwordMatch {
		return nil, ErrInvalidCredentials
	}

	return &User{
		ID:       username,
		Email:    username + "@localhost",
		Name:     username,
		Provider: "basic",
		CreateAt: time.Now(),
	}, nil
}

// authenticateToken validates a bearer token
func (m *Manager) authenticateToken(tokenValue string) (*User, error) {
	m.tokenMu.RLock()
	defer m.tokenMu.RUnlock()

	token, exists := m.tokens[tokenValue]
	if !exists {
		return nil, ErrInvalidToken
	}

	if time.Now().After(token.ExpiresAt) {
		return nil, ErrInvalidToken
	}

	return &User{
		ID:       token.UserID,
		Email:    token.UserID + "@localhost",
		Name:     token.UserID,
		Provider: "token",
		CreateAt: time.Now(),
	}, nil
}

// GenerateToken creates a new authentication token for a user
func (m *Manager) GenerateToken(userID string) (*Token, error) {
	tokenValue, err := generateRandomToken()
	if err != nil {
		return nil, err
	}

	token := &Token{
		Value:     tokenValue,
		UserID:    userID,
		ExpiresAt: time.Now().Add(30 * 24 * time.Hour), // 30 days
	}

	m.tokenMu.Lock()
	m.tokens[tokenValue] = token
	m.tokenMu.Unlock()

	return token, nil
}

// SetGoogleToken stores the Google access token for a session token so later
// Google API calls (e.g. Calendar) can be made on the user's behalf.
func (m *Manager) SetGoogleToken(sessionToken, googleAccessToken string, expiry time.Time) {
	m.tokenMu.Lock()
	defer m.tokenMu.Unlock()
	if t, ok := m.tokens[sessionToken]; ok {
		t.GoogleToken = googleAccessToken
		t.GoogleExpiry = expiry
	}
}

// GoogleTokenFor returns a still-valid Google access token for the session, if any.
func (m *Manager) GoogleTokenFor(sessionToken string) (string, bool) {
	m.tokenMu.RLock()
	defer m.tokenMu.RUnlock()
	t, ok := m.tokens[sessionToken]
	if !ok || t.GoogleToken == "" {
		return "", false
	}
	if !t.GoogleExpiry.IsZero() && time.Now().After(t.GoogleExpiry) {
		return "", false
	}
	return t.GoogleToken, true
}

// RevokeToken removes a token from the system
func (m *Manager) RevokeToken(tokenValue string) error {
	m.tokenMu.Lock()
	defer m.tokenMu.Unlock()

	delete(m.tokens, tokenValue)
	return nil
}

// cleanupExpiredTokens runs periodically to remove expired tokens
func (m *Manager) cleanupExpiredTokens() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for range ticker.C {
		m.tokenMu.Lock()
		now := time.Now()
		for value, token := range m.tokens {
			if now.After(token.ExpiresAt) {
				delete(m.tokens, value)
			}
		}
		m.tokenMu.Unlock()
	}
}

// Middleware returns an HTTP middleware for authentication
func (m *Manager) Middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Skip auth for public endpoints
		if isPublicEndpoint(r.URL.Path) {
			next(w, r)
			return
		}

		// Authenticate request
		user, err := m.Authenticate(r)
		if err != nil {
			if m.mode == AuthModeBasic {
				w.Header().Set("WWW-Authenticate", `Basic realm="EasyTracker"`)
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// Add user to context
		ctx := context.WithValue(r.Context(), "user", user)
		next(w, r.WithContext(ctx))
	}
}

// Helper functions

func extractBearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return ""
	}

	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		return ""
	}

	return parts[1]
}

func generateRandomToken() (string, error) {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}

func isPublicEndpoint(path string) bool {
	publicPaths := []string{
		"/",
		"/api/health",
		"/api/auth/login",
		"/api/auth/google/login",
		"/api/auth/google/callback",
		"/style.css",
		"/app.js",
		"/favicon.ico",
	}

	for _, p := range publicPaths {
		if path == p {
			return true
		}
	}

	return false
}

// GetUserFromContext extracts user from request context
func GetUserFromContext(r *http.Request) *User {
	if user, ok := r.Context().Value("user").(*User); ok {
		return user
	}
	return nil
}

// LoadConfigFromEnv loads auth configuration from environment variables
func LoadConfigFromEnv() *Config {
	mode := os.Getenv("AUTH_MODE")
	if mode == "" {
		mode = "none"
	}

	cfg := &Config{
		Mode:          AuthMode(mode),
		BasicUsername: os.Getenv("BASIC_USERNAME"),
		BasicPassword: os.Getenv("BASIC_PASSWORD"),
	}

	// Load Google OAuth config if mode is google
	if cfg.Mode == AuthModeGoogle {
		cfg.GoogleConfig = &GoogleConfig{
			ClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
			ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
			RedirectURL:  os.Getenv("GOOGLE_REDIRECT_URL"),
		}
		cfg.GoogleConfig.AllowedEmails = map[string]bool{}
		for _, e := range strings.Split(os.Getenv("GOOGLE_ALLOWED_EMAILS"), ",") {
			if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
				cfg.GoogleConfig.AllowedEmails[e] = true
			}
		}
		if cfg.GoogleConfig.RedirectURL == "" {
			cfg.GoogleConfig.RedirectURL = "http://localhost:8080/api/auth/google/callback"
		}
	}

	return cfg
}
