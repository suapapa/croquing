package config

import (
	"fmt"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Port             int      `envconfig:"PORT" default:"8080"`
	PixabayAPIKey    string   `envconfig:"PIXABAY_API_KEY" required:"true"`
	CORSOrigins      []string `envconfig:"CORS_ORIGINS" default:"*"`
	DrawDuration     string   `envconfig:"DRAW_DURATION" default:"5m"`
	AppName          string   `envconfig:"APP_NAME" default:""`
	AppLogo          string   `envconfig:"APP_LOGO" default:""`
	AppLogoLink      string   `envconfig:"APP_LOGO_LINK" default:"https://homin.dev"`
	DataDir          string   `envconfig:"DATA_DIR" default:"./data"`
	MaxUploadMB      int      `envconfig:"MAX_UPLOAD_MB" default:"10"`
	OIDCIssuerURL    string   `envconfig:"OIDC_ISSUER_URL" default:""`
	OIDCClientID     string   `envconfig:"OIDC_CLIENT_ID" default:""`
	OIDCClientSecret string   `envconfig:"OIDC_CLIENT_SECRET" default:""`
	OIDCRedirectURL  string   `envconfig:"OIDC_REDIRECT_URL" default:""`
	OIDCAdminRole    string   `envconfig:"OIDC_ADMIN_ROLE" default:"admin"`
	SessionSecret    string   `envconfig:"SESSION_SECRET" default:""`
	SessionTTL       string   `envconfig:"SESSION_TTL" default:"168h"`
	CookieSecure     bool     `envconfig:"COOKIE_SECURE" default:"true"`
	AuthDevMode      bool     `envconfig:"AUTH_DEV_MODE" default:"false"`
}

func Load() (*Config, error) {
	var cfg Config
	if err := envconfig.Process("", &cfg); err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	return &cfg, nil
}
