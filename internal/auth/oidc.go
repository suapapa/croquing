package auth

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Identity holds the normalized user claims returned after OIDC authentication.
type Identity struct {
	Sub       string
	Email     string
	Nickname  string
	AvatarURL string
	IsAdmin   bool
	IDToken   string
}

// OIDCProvider abstracts OIDC authorization code + PKCE exchange and RP-initiated logout.
type OIDCProvider interface {
	AuthCodeURL(state, pkceVerifier string) string
	Exchange(ctx context.Context, code, pkceVerifier string) (Identity, error)
	EndSessionURL(idTokenHint, postLogoutRedirectURI string) string
}

// OIDCConfig holds Keycloak OIDC client settings.
type OIDCConfig struct {
	IssuerURL    string
	ClientID     string
	ClientSecret string
	RedirectURL  string
	AdminRole    string
}

// KeycloakOIDCProvider implements OIDCProvider against a Keycloak realm.
type KeycloakOIDCProvider struct {
	oauth2Config       oauth2.Config
	verifier           *oidc.IDTokenVerifier
	accessTokenVerify  *oidc.IDTokenVerifier
	clientID           string
	adminRole          string
	endSessionEndpoint string
}

// NewKeycloakOIDCProvider initializes OIDC discovery against Keycloak.
func NewKeycloakOIDCProvider(ctx context.Context, cfg OIDCConfig) (*KeycloakOIDCProvider, error) {
	if cfg.IssuerURL == "" || cfg.ClientID == "" || cfg.RedirectURL == "" {
		return nil, fmt.Errorf("oidc issuer_url, client_id, and redirect_url are required")
	}

	provider, err := oidc.NewProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("discover oidc provider %q: %w", cfg.IssuerURL, err)
	}

	var discovery struct {
		EndSessionEndpoint string `json:"end_session_endpoint"`
	}
	_ = provider.Claims(&discovery)

	return &KeycloakOIDCProvider{
		oauth2Config: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  cfg.RedirectURL,
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		},
		verifier:           provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		accessTokenVerify:  provider.Verifier(&oidc.Config{SkipClientIDCheck: true}),
		clientID:           cfg.ClientID,
		adminRole:          cfg.AdminRole,
		endSessionEndpoint: discovery.EndSessionEndpoint,
	}, nil
}

// AuthCodeURL returns the Keycloak authorization URL with PKCE S256 challenge.
func (p *KeycloakOIDCProvider) AuthCodeURL(state, pkceVerifier string) string {
	return p.oauth2Config.AuthCodeURL(
		state,
		oauth2.S256ChallengeOption(pkceVerifier),
	)
}

type keycloakClaims struct {
	Sub               string `json:"sub"`
	Email             string `json:"email"`
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
	Picture           string `json:"picture"`
	RealmAccess       struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
	ResourceAccess map[string]struct {
		Roles []string `json:"roles"`
	} `json:"resource_access"`
}

// Exchange exchanges an authorization code + PKCE verifier for a verified Identity.
func (p *KeycloakOIDCProvider) Exchange(ctx context.Context, code, pkceVerifier string) (Identity, error) {
	token, err := p.oauth2Config.Exchange(ctx, code, oauth2.VerifierOption(pkceVerifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchange authorization code: %w", err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return Identity{}, fmt.Errorf("id_token missing from token response")
	}

	idToken, err := p.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return Identity{}, fmt.Errorf("verify id_token: %w", err)
	}

	var claims keycloakClaims
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("parse id_token claims: %w", err)
	}

	identity := identityFromKeycloakClaims(claims, p.clientID, p.adminRole, rawIDToken)
	// Keycloak includes realm_access/resource_access roles in the access token by default
	// and often omits them from the ID token unless the mapper is customized.
	if !identity.IsAdmin && token.AccessToken != "" && p.accessTokenVerify != nil {
		if accessToken, err := p.accessTokenVerify.Verify(ctx, token.AccessToken); err == nil {
			var accessClaims keycloakClaims
			if err := accessToken.Claims(&accessClaims); err == nil {
				identity.IsAdmin = hasAdminRole(accessClaims, p.clientID, p.adminRole)
			}
		}
	}
	return identity, nil
}

// EndSessionURL builds the RP-initiated logout URL if supported by the discovery document.
func (p *KeycloakOIDCProvider) EndSessionURL(idTokenHint, postLogoutRedirectURI string) string {
	if p.endSessionEndpoint == "" {
		return ""
	}
	u, err := url.Parse(p.endSessionEndpoint)
	if err != nil {
		return ""
	}
	q := u.Query()
	if idTokenHint != "" {
		q.Set("id_token_hint", idTokenHint)
	}
	if postLogoutRedirectURI != "" {
		q.Set("post_logout_redirect_uri", postLogoutRedirectURI)
	}
	if p.clientID != "" {
		q.Set("client_id", p.clientID)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func identityFromKeycloakClaims(claims keycloakClaims, clientID, adminRole, rawIDToken string) Identity {
	nickname := strings.TrimSpace(claims.Name)
	if nickname == "" {
		nickname = strings.TrimSpace(claims.PreferredUsername)
	}
	if nickname == "" && claims.Email != "" {
		nickname = strings.Split(claims.Email, "@")[0]
	}
	if nickname == "" {
		nickname = "Artist"
	}

	return Identity{
		Sub:       claims.Sub,
		Email:     claims.Email,
		Nickname:  nickname,
		AvatarURL: claims.Picture,
		IsAdmin:   hasAdminRole(claims, clientID, adminRole),
		IDToken:   rawIDToken,
	}
}

func hasAdminRole(claims keycloakClaims, clientID, adminRole string) bool {
	if adminRole == "" {
		return false
	}
	if slices.Contains(claims.RealmAccess.Roles, adminRole) {
		return true
	}
	if clientAccess, ok := claims.ResourceAccess[clientID]; ok {
		if slices.Contains(clientAccess.Roles, adminRole) {
			return true
		}
	}
	return false
}
