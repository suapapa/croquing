package httpserver

import (
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	defaultAppLogo       = "/example_logo.png"
	defaultOGImage       = "/og-image.png"
	defaultOGImageType   = "image/png"
	defaultOGImageWidth  = "1200"
	defaultOGImageHeight = "630"
	defaultAppTitle      = "Croquing"
	defaultOGDescription = "Real-time croquis meetups with synchronized photos and timers."
)

var socialMetaTagPattern = regexp.MustCompile(`(?is)[ \t]*<meta\b[^>]*\b(?:property="og:[^"]*"|name="twitter:[^"]*")[^>]*\/?>[ \t]*\r?\n?`)

type socialMeta struct {
	SiteName    string
	Title       string
	Description string
	Image       string
	ImageType   string
	ImageWidth  string
	ImageHeight string
	ImageAlt    string
	URL         string
}

func resolveAppTitle(appName string) string {
	if trimmed := strings.TrimSpace(appName); trimmed != "" {
		return trimmed
	}
	return defaultAppTitle
}

func resolveAppLogo(appLogo string) string {
	if trimmed := strings.TrimSpace(appLogo); trimmed != "" {
		return trimmed
	}
	return defaultAppLogo
}

func resolveOGImage(appLogo string) (path string, isDefaultBanner bool) {
	trimmed := strings.TrimSpace(appLogo)
	if trimmed == "" || trimmed == defaultAppLogo {
		return defaultOGImage, true
	}
	return trimmed, false
}

func stripSocialMetaTags(htmlContent string) string {
	return socialMetaTagPattern.ReplaceAllString(htmlContent, "")
}

func requestScheme(c *gin.Context) string {
	if c.Request.TLS != nil {
		return "https"
	}
	if proto := c.GetHeader("X-Forwarded-Proto"); proto != "" {
		first := strings.ToLower(strings.TrimSpace(strings.Split(proto, ",")[0]))
		if first == "http" || first == "https" {
			return first
		}
	}
	if c.Request.URL != nil && c.Request.URL.Scheme != "" {
		return c.Request.URL.Scheme
	}
	return "http"
}

func requestAbsoluteURL(c *gin.Context) string {
	scheme := requestScheme(c)
	host := c.Request.Host
	if host == "" {
		host = "localhost"
	}

	pageURL := url.URL{
		Scheme: scheme,
		Host:   host,
		Path:   c.Request.URL.Path,
	}
	return pageURL.String()
}

func absoluteAssetURL(c *gin.Context, assetPath string) string {
	if parsed, err := url.Parse(assetPath); err == nil && parsed.IsAbs() {
		return assetPath
	}

	base, err := url.Parse(requestAbsoluteURL(c))
	if err != nil {
		return assetPath
	}

	path := assetPath
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	base.Path = path
	base.RawQuery = ""
	base.Fragment = ""
	return base.String()
}

func buildSocialMetaTags(c *gin.Context, appName, appLogo string) string {
	title := resolveAppTitle(appName)
	imagePath, isDefaultBanner := resolveOGImage(appLogo)
	meta := socialMeta{
		SiteName:    title,
		Title:       title,
		Description: defaultOGDescription,
		Image:       absoluteAssetURL(c, imagePath),
		ImageAlt:    title + " — Real-time croquis meetups",
		URL:         requestAbsoluteURL(c),
	}
	if isDefaultBanner {
		meta.ImageType = defaultOGImageType
		meta.ImageWidth = defaultOGImageWidth
		meta.ImageHeight = defaultOGImageHeight
	}
	return renderSocialMetaTags(meta)
}

func renderSocialMetaTags(meta socialMeta) string {
	title := html.EscapeString(meta.Title)
	siteName := html.EscapeString(meta.SiteName)
	if siteName == "" {
		siteName = title
	}
	description := html.EscapeString(meta.Description)
	image := html.EscapeString(meta.Image)
	imageAlt := html.EscapeString(meta.ImageAlt)
	pageURL := html.EscapeString(meta.URL)

	var b strings.Builder
	b.WriteString(`<meta property="og:type" content="website" />` + "\n    ")
	b.WriteString(`<meta property="og:site_name" content="` + siteName + `" />` + "\n    ")
	b.WriteString(`<meta property="og:title" content="` + title + `" />` + "\n    ")
	b.WriteString(`<meta property="og:description" content="` + description + `" />` + "\n    ")
	b.WriteString(`<meta property="og:image" content="` + image + `" />` + "\n    ")
	if meta.ImageType != "" {
		b.WriteString(`<meta property="og:image:type" content="` + html.EscapeString(meta.ImageType) + `" />` + "\n    ")
	}
	if meta.ImageWidth != "" {
		b.WriteString(`<meta property="og:image:width" content="` + html.EscapeString(meta.ImageWidth) + `" />` + "\n    ")
	}
	if meta.ImageHeight != "" {
		b.WriteString(`<meta property="og:image:height" content="` + html.EscapeString(meta.ImageHeight) + `" />` + "\n    ")
	}
	if imageAlt != "" {
		b.WriteString(`<meta property="og:image:alt" content="` + imageAlt + `" />` + "\n    ")
	}
	b.WriteString(`<meta property="og:url" content="` + pageURL + `" />` + "\n    ")
	b.WriteString(`<meta name="twitter:card" content="summary_large_image" />` + "\n    ")
	b.WriteString(`<meta name="twitter:title" content="` + title + `" />` + "\n    ")
	b.WriteString(`<meta name="twitter:description" content="` + description + `" />` + "\n    ")
	b.WriteString(`<meta name="twitter:image" content="` + image + `" />` + "\n    ")
	if imageAlt != "" {
		b.WriteString(`<meta name="twitter:image:alt" content="` + imageAlt + `" />` + "\n    ")
	}
	return b.String()
}

func injectBeforeHeadClose(htmlContent, injection string) string {
	const needle = "</head>"
	if idx := strings.Index(htmlContent, needle); idx >= 0 {
		return htmlContent[:idx] + injection + htmlContent[idx:]
	}
	return htmlContent
}

func withAppTitle(htmlContent, appName string) string {
	title := html.EscapeString(resolveAppTitle(appName))

	const openTag = "<title>"
	const closeTag = "</title>"

	start := strings.Index(htmlContent, openTag)
	if start < 0 {
		return htmlContent
	}
	contentStart := start + len(openTag)
	end := strings.Index(htmlContent[contentStart:], closeTag)
	if end < 0 {
		return htmlContent
	}

	return htmlContent[:contentStart] + title + htmlContent[contentStart+end:]
}
