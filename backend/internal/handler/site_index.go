package handler

import (
	"bytes"
	"fmt"
	"html"
	"log"
	"net/http"
	"strings"

	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// 站点元数据由后端渲染：搜索引擎抓取首页时不执行前端 JS，静态构建产物里的
// 标题、描述、OG 和图标只能是构建时的内置值，后台「站点及外观」的配置不会生效。
// 这里按当前外观替换 index.html 中的标记块，未配置时回落到内置品牌默认值。
const (
	siteMetadataStart = "<!--site-metadata:start-->"
	siteMetadataEnd   = "<!--site-metadata:end-->"

	defaultSiteBrandName   = "织影"
	defaultSiteTitle       = defaultSiteBrandName
	defaultSiteDescription = defaultSiteBrandName + "，面向 AI 影视与短剧创作的工作台。"
	defaultSiteIcon        = "/logo-zhiying.png"
	defaultSiteTouchIcon   = defaultSiteIcon
)

// SiteIndexRenderer keeps the template bound to the running binary. The same
// renderer serves the homepage and SPA deep links without a separate web volume.
func SiteIndexRenderer(svc *service.Service) func(*gin.Context, []byte) []byte {
	return func(c *gin.Context, body []byte) []byte {
		appearance, err := svc.Appearance()
		if err != nil {
			log.Printf("site index appearance lookup failed: %v", err)
			appearance = nil
		}
		block := renderSiteMetadata(requestOrigin(c), siteCanonicalPath(c), appearance)
		return replaceSiteMetadata(body, block)
	}
}

func siteCanonicalPath(c *gin.Context) string {
	path := c.Request.URL.EscapedPath()
	if path == "" || path == "/index.html" || len(path) > 512 || strings.HasPrefix(c.Request.URL.Path, "/share/canvas/") {
		return "/"
	}
	return path
}

func replaceSiteMetadata(body []byte, block string) []byte {
	start := bytes.Index(body, []byte(siteMetadataStart))
	end := bytes.Index(body, []byte(siteMetadataEnd))
	if start < 0 || end < 0 || end < start {
		log.Printf("site index metadata markers missing; serving built-in markup")
		return body
	}
	var out bytes.Buffer
	out.Write(body[:start+len(siteMetadataStart)])
	out.WriteString("\n")
	out.WriteString(block)
	out.WriteString("\n        ")
	out.Write(body[end:])
	return out.Bytes()
}

type siteMetadata struct {
	title       string
	description string
	keywords    string
	siteName    string
	canonical   string
	iconURL     string
	touchIcon   string
	themeColor  string
	imageURL    string
}

func renderSiteMetadata(origin string, path string, appearance *service.PublicAppearanceSetting) string {
	meta := siteMetadata{
		title:       defaultSiteTitle,
		description: defaultSiteDescription,
		siteName:    defaultSiteBrandName,
		canonical:   joinSiteOrigin(origin, path),
		iconURL:     defaultSiteIcon,
		touchIcon:   defaultSiteTouchIcon,
	}
	if appearance != nil {
		if value := strings.TrimSpace(appearance.SEOTitle); value != "" {
			meta.title = value
		}
		if value := strings.TrimSpace(appearance.SEODescription); value != "" {
			meta.description = value
		}
		meta.keywords = strings.TrimSpace(appearance.SEOKeywords)
		if value := strings.TrimSpace(appearance.BrandName); value != "" {
			meta.siteName = value
		}
		meta.themeColor = strings.TrimSpace(appearance.ActiveSkin.Tokens.Light.Canvas)
		if appearance.LogoConfigured {
			// 图标走专用公开路径而不是 /api：robots.txt 屏蔽了 /api/，
			// 爬虫不会去抓被 robots 规则排除的 favicon。
			icon := "/brand-icon?v=" + strings.TrimSpace(appearance.Revision)
			meta.iconURL = icon
			meta.touchIcon = icon
			meta.imageURL = joinSiteOrigin(origin, icon)
		}
	}

	var builder strings.Builder
	line := func(format string, args ...any) {
		builder.WriteString("        ")
		builder.WriteString(fmt.Sprintf(format, args...))
		builder.WriteString("\n")
	}
	line(`<meta name="description" content="%s" />`, html.EscapeString(meta.description))
	line(`<meta name="robots" content="index,follow" />`)
	if isSiteColor(meta.themeColor) {
		line(`<meta name="theme-color" content="%s" />`, meta.themeColor)
	}
	line(`<meta property="og:type" content="website" />`)
	line(`<meta property="og:title" content="%s" />`, html.EscapeString(meta.title))
	line(`<meta property="og:description" content="%s" />`, html.EscapeString(meta.description))
	line(`<meta property="og:site_name" content="%s" />`, html.EscapeString(meta.siteName))
	if meta.imageURL != "" {
		line(`<meta property="og:image" content="%s" />`, html.EscapeString(meta.imageURL))
	}
	line(`<meta name="twitter:card" content="%s" />`, twitterCard(meta.imageURL))
	line(`<meta name="twitter:title" content="%s" />`, html.EscapeString(meta.title))
	line(`<meta name="twitter:description" content="%s" />`, html.EscapeString(meta.description))
	if meta.keywords != "" {
		line(`<meta name="keywords" content="%s" />`, html.EscapeString(meta.keywords))
	}
	line(`<link rel="canonical" href="%s" />`, html.EscapeString(meta.canonical))
	line(`<link rel="sitemap" type="application/xml" href="/sitemap.xml" />`)
	line(`<link rel="icon" href="%s" />`, html.EscapeString(meta.iconURL))
	line(`<link rel="apple-touch-icon" href="%s" />`, html.EscapeString(meta.touchIcon))
	line(`<title>%s</title>`, html.EscapeString(meta.title))
	return strings.TrimSuffix(builder.String(), "\n")
}

func twitterCard(imageURL string) string {
	if imageURL == "" {
		return "summary"
	}
	return "summary_large_image"
}

func joinSiteOrigin(origin string, path string) string {
	if origin == "" {
		return path
	}
	return origin + path
}

// isSiteColor 只放行 #rgb/#rrggbb(#aa) 形式，外观配置已校验，这里再兜一层。
func isSiteColor(value string) bool {
	if len(value) < 4 || value[0] != '#' {
		return false
	}
	if len(value) != 4 && len(value) != 7 && len(value) != 9 {
		return false
	}
	for _, char := range value[1:] {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}

func serveBrandIcon(c *gin.Context, svc *service.Service) {
	appearance, err := svc.Appearance()
	if err != nil {
		log.Printf("brand icon appearance lookup failed: %v", err)
		c.Status(http.StatusNotFound)
		return
	}
	if !appearance.LogoConfigured {
		c.Status(http.StatusNotFound)
		return
	}
	delivery, err := svc.PrepareAppearanceAssetDelivery(service.AppearanceAssetLogo, resourceAccessOptions(c), c.GetHeader("Range"))
	if err != nil {
		// 只配置了深色 Logo 时 light slot 为空，退回深色槽位。
		delivery, err = svc.PrepareAppearanceAssetDelivery(service.AppearanceAssetDarkLogo, resourceAccessOptions(c), c.GetHeader("Range"))
	}
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	serveResourceDelivery(c, delivery, "public, max-age=86400", "")
}
