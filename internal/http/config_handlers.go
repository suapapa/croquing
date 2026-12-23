package httpserver

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type publicConfigResponse struct {
	AppName     string `json:"app_name"`
	AppLogo     string `json:"app_logo"`
	AppLogoLink string `json:"app_logo_link"`
	AuthEnabled bool   `json:"auth_enabled"`
	AuthDevMode bool   `json:"auth_dev_mode"`
}

func registerConfigRoutes(r *gin.RouterGroup, appName string, appLogo string, appLogoLink string, authEnabled bool, authDevMode bool) {
	r.GET("/config", publicConfigHandler(appName, appLogo, appLogoLink, authEnabled, authDevMode))
}

func publicConfigHandler(appName string, appLogo string, appLogoLink string, authEnabled bool, authDevMode bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, publicConfigResponse{
			AppName:     appName,
			AppLogo:     appLogo,
			AppLogoLink: appLogoLink,
			AuthEnabled: authEnabled,
			AuthDevMode: authDevMode,
		})
	}
}
