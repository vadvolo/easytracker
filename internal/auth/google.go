package auth

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	googleAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL = "https://oauth2.googleapis.com/token"
	googleUserURL  = "https://www.googleapis.com/oauth2/v2/userinfo"
)

type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
	// AllowedEmails is the allowlist of Google accounts (lowercase). Empty = deny all.
	AllowedEmails map[string]bool
}

type GoogleTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	IDToken      string `json:"id_token,omitempty"`
}

type GoogleUserInfo struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	Locale        string `json:"locale"`
}

// GetGoogleAuthURL generates the Google OAuth2 authorization URL
func (m *Manager) GetGoogleAuthURL(state string) string {
	if m.googleConfig == nil {
		return ""
	}

	params := url.Values{}
	params.Set("client_id", m.googleConfig.ClientID)
	params.Set("redirect_uri", m.googleConfig.RedirectURL)
	params.Set("response_type", "code")
	params.Set("scope", "openid email profile https://www.googleapis.com/auth/calendar.events")
	params.Set("state", state)
	params.Set("access_type", "offline")
	params.Set("prompt", "consent")

	return googleAuthURL + "?" + params.Encode()
}

// ExchangeGoogleCode exchanges an authorization code for an access token
func (m *Manager) ExchangeGoogleCode(code string) (*GoogleTokenResponse, error) {
	if m.googleConfig == nil {
		return nil, fmt.Errorf("google auth not configured")
	}

	data := url.Values{}
	data.Set("code", code)
	data.Set("client_id", m.googleConfig.ClientID)
	data.Set("client_secret", m.googleConfig.ClientSecret)
	data.Set("redirect_uri", m.googleConfig.RedirectURL)
	data.Set("grant_type", "authorization_code")

	resp, err := http.Post(googleTokenURL, "application/x-www-form-urlencoded", strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to exchange code: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("token exchange failed: %s", body)
	}

	var tokenResp GoogleTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("failed to decode token response: %w", err)
	}

	return &tokenResp, nil
}

// GetGoogleUserInfo fetches user information from Google
func (m *Manager) GetGoogleUserInfo(accessToken string) (*GoogleUserInfo, error) {
	req, err := http.NewRequest("GET", googleUserURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+accessToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get user info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("failed to get user info: %s", body)
	}

	var userInfo GoogleUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		return nil, fmt.Errorf("failed to decode user info: %w", err)
	}

	return &userInfo, nil
}

// AuthenticateGoogleUser processes Google OAuth callback and returns a user
func (m *Manager) AuthenticateGoogleUser(code string) (*User, *Token, error) {
	// Exchange code for token
	tokenResp, err := m.ExchangeGoogleCode(code)
	if err != nil {
		return nil, nil, err
	}

	// Get user info
	userInfo, err := m.GetGoogleUserInfo(tokenResp.AccessToken)
	if err != nil {
		return nil, nil, err
	}

	if !userInfo.VerifiedEmail || !m.googleConfig.AllowedEmails[strings.ToLower(userInfo.Email)] {
		return nil, nil, ErrNotAllowed
	}

	// Create user object
	user := &User{
		ID:       userInfo.ID,
		Email:    userInfo.Email,
		Name:     userInfo.Name,
		Picture:  userInfo.Picture,
		Provider: "google",
		CreateAt: time.Now(),
	}

	// Generate internal token
	token, err := m.GenerateToken(user.ID)
	if err != nil {
		return nil, nil, err
	}

	// Retain the Google access token for this session for Google API calls
	// (e.g. Calendar). Access tokens are short-lived (~1h); we store the expiry.
	expiry := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
	m.SetGoogleToken(token.Value, tokenResp.AccessToken, expiry)

	return user, token, nil
}
