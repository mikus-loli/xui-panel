// Package sub provides subscription handlers for the 3x-ui panel, serving
// subscription links and JSON/Clash configurations.
package sub

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/web/locale"
	"github.com/mhsanaei/3x-ui/v3/internal/web/middleware"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"

	"github.com/gin-gonic/gin"
)

// Server serves subscription links and configurations inside the panel HTTP server.
type Server struct {
	handler  http.Handler
	prefixes []string

	sub            *SUBController
	settingService service.SettingService

	ctx    context.Context
	cancel context.CancelFunc
}

// NewServer creates a new subscription server instance with a cancellable context.
func NewServer() *Server {
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{
		ctx:    ctx,
		cancel: cancel,
	}
}

// initRouter configures the subscription server's Gin engine, middleware,
// templates and static assets and returns the ready-to-use engine.
func (s *Server) initRouter() (*gin.Engine, error) {
	// Always run in release mode for the subscription server
	gin.DefaultWriter = io.Discard
	gin.DefaultErrorWriter = io.Discard
	gin.SetMode(gin.ReleaseMode)

	engine := gin.Default()
	engine.Use(middleware.DatabaseWork(service.BeginDatabaseWork))

	subDomain, err := s.settingService.GetSubDomain()
	if err != nil {
		return nil, err
	}

	if subDomain != "" {
		engine.Use(middleware.DomainValidatorMiddleware(subDomain))
	}

	LinksPath, err := s.settingService.GetSubPath()
	if err != nil {
		return nil, err
	}

	JsonPath, err := s.settingService.GetSubJsonPath()
	if err != nil {
		return nil, err
	}

	ClashPath, err := s.settingService.GetSubClashPath()
	if err != nil {
		return nil, err
	}

	subJsonEnable, err := s.settingService.GetSubJsonEnable()
	if err != nil {
		return nil, err
	}

	subClashEnable, err := s.settingService.GetSubClashEnable()
	if err != nil {
		return nil, err
	}

	subClashAutoDetect, err := s.settingService.GetSubClashAutoDetect()
	if err != nil {
		subClashAutoDetect = false
	}

	subJsonAutoDetect, err := s.settingService.GetSubJsonAutoDetect()
	if err != nil {
		subJsonAutoDetect = false
	}

	subJsonAlwaysArray, err := s.settingService.GetSubJsonAlwaysArray()
	if err != nil {
		subJsonAlwaysArray = false
	}

	subJsonUserAgentRegex, err := s.settingService.GetSubJsonUserAgentRegex()
	if err != nil {
		subJsonUserAgentRegex = service.DefaultSubJsonUserAgentRegex
	}

	subClashUserAgentRegex, err := s.settingService.GetSubClashUserAgentRegex()
	if err != nil {
		subClashUserAgentRegex = service.DefaultSubClashUserAgentRegex
	}

	// Set base_path based on LinksPath for template rendering
	// Ensure LinksPath ends with "/" for proper asset URL generation
	basePath := LinksPath
	if basePath != "/" && !strings.HasSuffix(basePath, "/") {
		basePath += "/"
	}
	// logger.Debug("sub: Setting base_path to:", basePath)
	engine.Use(func(c *gin.Context) {
		c.Set("base_path", basePath)
	})

	Encrypt, err := s.settingService.GetSubEncrypt()
	if err != nil {
		return nil, err
	}

	RemarkTemplate, err := s.settingService.GetRemarkTemplate()
	if err != nil {
		RemarkTemplate = ""
	}

	SubUpdates, err := s.settingService.GetSubUpdates()
	if err != nil {
		SubUpdates = "10"
	}

	// Off by default; an unreadable limit falls back to the default instead of failing the start.
	subRateLimitEnable, err := s.settingService.GetSubRateLimitEnable()
	if err != nil {
		return nil, err
	}
	var subRateLimiterInst *subRateLimiter
	subRateTrustedCIDRs := service.DefaultTrustedProxyCIDRs
	if subRateLimitEnable {
		subRateLimit, err := s.settingService.GetSubRateLimit()
		if err != nil || subRateLimit < 1 {
			subRateLimit = subRateLimitDefaultPerMinute
		}
		subRateLimit = min(subRateLimit, subRateLimitMaxPerMinute)
		subRateLimiterInst = newSubRateLimiter(subRateLimit, subRateLimitWindow)
		if value, err := s.settingService.GetTrustedProxyCIDRs(); err == nil && strings.TrimSpace(value) != "" {
			subRateTrustedCIDRs = value
		}
	}

	SubJsonMux, err := s.settingService.GetSubJsonMux()
	if err != nil {
		SubJsonMux = ""
	}

	SubJsonRules, err := s.settingService.GetSubJsonRules()
	if err != nil {
		SubJsonRules = ""
	}

	SubJsonRoutingRules, err := s.settingService.GetSubJsonRoutingRules()
	if err != nil {
		SubJsonRoutingRules = ""
	}

	SubJsonDns, err := s.settingService.GetSubJsonDns()
	if err != nil {
		SubJsonDns = ""
	}

	SubJsonFinalMask, err := s.settingService.GetSubJsonFinalMask()
	if err != nil {
		SubJsonFinalMask = ""
	}

	SubJsonObservatory, err := s.settingService.GetSubJsonObservatory()
	if err != nil {
		SubJsonObservatory = ""
	}

	SubClashEnableRouting, err := s.settingService.GetSubClashEnableRouting()
	if err != nil {
		SubClashEnableRouting = false
	}

	SubClashRules, err := s.settingService.GetSubClashRules()
	if err != nil {
		SubClashRules = ""
	}

	SubClashRemoteDNS, err := s.settingService.GetSubClashRemoteDNS()
	if err != nil {
		SubClashRemoteDNS = false
	}

	SubTitle, err := s.settingService.GetSubTitle()
	if err != nil {
		SubTitle = ""
	}

	SubSupportUrl, err := s.settingService.GetSubSupportUrl()
	if err != nil {
		SubSupportUrl = ""
	}

	SubProfileUrl, err := s.settingService.GetSubProfileUrl()
	if err != nil {
		SubProfileUrl = ""
	}
	SubProfileMode, err := s.settingService.GetSubProfileMode()
	if err != nil {
		SubProfileMode = service.SubProfileModeNone
	}

	SubAnnounce, err := s.settingService.GetSubAnnounce()
	if err != nil {
		SubAnnounce = ""
	}

	SubEnableRouting, err := s.settingService.GetSubEnableRouting()
	if err != nil {
		return nil, err
	}

	SubRoutingRules, err := s.settingService.GetSubRoutingRules()
	if err != nil {
		SubRoutingRules = ""
	}

	SubHideSettings, err := s.settingService.GetSubHideSettings()
	if err != nil {
		SubHideSettings = false
	}

	SubIncyEnableRouting, err := s.settingService.GetSubIncyEnableRouting()
	if err != nil {
		SubIncyEnableRouting = false
	}

	SubIncyRoutingRules, err := s.settingService.GetSubIncyRoutingRules()
	if err != nil {
		SubIncyRoutingRules = ""
	}

	happCfg := HappConfig{}
	happCfg.AutoDetect, _ = s.settingService.GetSubHappAutoDetect()
	happCfg.ProviderId, _ = s.settingService.GetSubHappProviderId()
	happCfg.NewUrl, _ = s.settingService.GetSubHappNewUrl()
	happCfg.FallbackUrl, _ = s.settingService.GetSubHappFallbackUrl()
	happCfg.SubInfoColor, _ = s.settingService.GetSubHappSubInfoColor()
	happCfg.SubInfoText, _ = s.settingService.GetSubHappSubInfoText()
	happCfg.SubInfoButtonText, _ = s.settingService.GetSubHappSubInfoButtonText()
	happCfg.SubInfoButtonLink, _ = s.settingService.GetSubHappSubInfoButtonLink()
	happCfg.SubExpire, _ = s.settingService.GetSubHappSubExpire()
	happCfg.SubExpireButtonLink, _ = s.settingService.GetSubHappSubExpireButtonLink()
	happCfg.NotificationExpire, _ = s.settingService.GetSubHappNotificationExpire()
	happCfg.NoLimit, _ = s.settingService.GetSubHappNoLimit()
	happCfg.AlwaysHwid, _ = s.settingService.GetSubHappAlwaysHwid()
	happCfg.TunMode, _ = s.settingService.GetSubHappTunMode()
	happCfg.TunType, _ = s.settingService.GetSubHappTunType()
	happCfg.ExcludeRoutes, _ = s.settingService.GetSubHappExcludeRoutes()
	happCfg.ExcludeApns, _ = s.settingService.GetSubHappExcludeApns()
	happCfg.ColorProfile, _ = s.settingService.GetSubHappColorProfile()
	happCfg.PingType, _ = s.settingService.GetSubHappPingType()
	happCfg.AutoConnect, _ = s.settingService.GetSubHappAutoConnect()
	happCfg.AutoConnectType, _ = s.settingService.GetSubHappAutoConnectType()
	happCfg.PerAppMode, _ = s.settingService.GetSubHappPerAppMode()
	happCfg.PerAppList, _ = s.settingService.GetSubHappPerAppList()
	happCfg.LocalProxyAuth, _ = s.settingService.GetSubHappLocalProxyAuth()

	incyCfg := IncyConfig{}
	incyCfg.AutoDetect, _ = s.settingService.GetSubIncyAppAutoDetect()
	incyCfg.ProfileDescription, _ = s.settingService.GetSubIncyProfileDescription()
	incyCfg.SortOrder, _ = s.settingService.GetSubIncySortOrder()
	incyCfg.SupportEmail, _ = s.settingService.GetSubIncySupportEmail()
	incyCfg.AnnounceUrl, _ = s.settingService.GetSubIncyAnnounceUrl()
	incyCfg.PremiumUrl, _ = s.settingService.GetSubIncyPremiumUrl()
	incyCfg.BannerText, _ = s.settingService.GetSubIncyBannerText()
	incyCfg.BannerButtonText, _ = s.settingService.GetSubIncyBannerButtonText()
	incyCfg.BannerButtonUrl, _ = s.settingService.GetSubIncyBannerButtonUrl()
	incyCfg.BannerBgColor, _ = s.settingService.GetSubIncyBannerBgColor()
	incyCfg.BannerButtonColor, _ = s.settingService.GetSubIncyBannerButtonColor()
	incyCfg.HideUrl, _ = s.settingService.GetSubIncyHideUrl()
	incyCfg.HideCheck, _ = s.settingService.GetSubIncyHideCheck()
	incyCfg.NoLimitEnabled, _ = s.settingService.GetSubIncyNoLimitEnabled()
	incyCfg.PerAppProxyEnable, _ = s.settingService.GetSubIncyPerAppEnable()
	incyCfg.PerAppProxyMode, _ = s.settingService.GetSubIncyPerAppMode()
	incyCfg.PerAppProxyList, _ = s.settingService.GetSubIncyPerAppList()
	incyCfg.FragmentationEnable, _ = s.settingService.GetSubIncyFragmentationEnable()
	incyCfg.FragmentationLength, _ = s.settingService.GetSubIncyFragmentLength()
	incyCfg.FragmentationInterval, _ = s.settingService.GetSubIncyFragmentInterval()
	incyCfg.FragmentationPackets, _ = s.settingService.GetSubIncyFragmentPackets()
	incyCfg.NoisesEnable, _ = s.settingService.GetSubIncyNoisesEnable()
	incyCfg.NoisesType, _ = s.settingService.GetSubIncyNoisesType()
	incyCfg.NoisesPacket, _ = s.settingService.GetSubIncyNoisesPacket()
	incyCfg.NoisesDelay, _ = s.settingService.GetSubIncyNoisesDelay()
	incyCfg.ServerAddressResolveEnable, _ = s.settingService.GetSubIncyResolveEnable()
	incyCfg.ServerAddressResolveDnsDomain, _ = s.settingService.GetSubIncyResolveDnsDomain()
	incyCfg.ServerAddressResolveDnsIp, _ = s.settingService.GetSubIncyResolveDnsIp()

	// set per-request localizer from headers/cookies
	engine.Use(locale.LocalizerMiddleware())

	// Mount the Vite-built dist/assets/ so the subscription page's JS/CSS
	// bundles load from `/assets/...`. Also mount the same FS under the
	// subscription path prefix (LinksPath + "assets") so reverse proxies
	// running the panel under a URI prefix can resolve those URLs too.
	// Note: LinksPath always starts and ends with "/" (validated in settings).
	var linksPathForAssets string
	if LinksPath == "/" {
		linksPathForAssets = "/assets"
	} else {
		linksPathForAssets = strings.TrimRight(LinksPath, "/") + "/assets"
	}

	var assetsFS http.FileSystem
	if _, err := os.Stat("internal/web/dist/assets"); err == nil {
		assetsFS = http.FS(os.DirFS("internal/web/dist/assets"))
	} else if subFS, err := fs.Sub(distFS, "dist/assets"); err == nil {
		assetsFS = http.FS(subFS)
	} else {
		logger.Error("sub: failed to mount embedded dist assets:", err)
	}

	if assetsFS != nil {
		engine.StaticFS("/assets", assetsFS)
		if linksPathForAssets != "/assets" {
			engine.StaticFS(linksPathForAssets, assetsFS)
		}

		// Browser may resolve subpage assets relative to the request URL —
		// /sub/<basePath>/<subId>/assets/... — so route those to the same FS.
		if LinksPath != "/" {
			engine.Use(func(c *gin.Context) {
				path := c.Request.URL.Path
				pathPrefix := strings.TrimRight(LinksPath, "/") + "/"
				if strings.HasPrefix(path, pathPrefix) && strings.Contains(path, "/assets/") {
					_, after, ok := strings.Cut(path, "/assets/")
					if ok {
						assetPath := after // +8 to skip "/assets/"
						if assetPath != "" {
							c.FileFromFS(assetPath, assetsFS)
							c.Abort()
							return
						}
					}
				}
				c.Next()
			})
		}
	}

	g := engine.Group("/")

	s.sub = NewSUBController(g,
		WithSUBPath(LinksPath),
		WithSUBJsonPath(JsonPath),
		WithSUBClashPath(ClashPath),
		WithSUBClashAutoDetect(subClashAutoDetect),
		WithSUBClashUserAgentRegex(subClashUserAgentRegex),
		WithSUBJsonAutoDetect(subJsonAutoDetect),
		WithSUBJsonUserAgentRegex(subJsonUserAgentRegex),
		WithSUBJsonAlwaysArray(subJsonAlwaysArray),
		WithSUBJsonEnabled(subJsonEnable),
		WithSUBClashEnabled(subClashEnable),
		WithSUBEncryption(Encrypt),
		WithSUBRemarkTemplate(RemarkTemplate),
		WithSUBUpdateInterval(SubUpdates),
		WithSUBJsonMux(SubJsonMux),
		WithSUBJsonRules(SubJsonRules),
		WithSUBJsonRoutingRules(SubJsonRoutingRules),
		WithSUBJsonDns(SubJsonDns),
		WithSUBJsonFinalMask(SubJsonFinalMask),
		WithSUBJsonObservatory(SubJsonObservatory),
		WithSUBClashEnableRouting(SubClashEnableRouting),
		WithSUBClashRules(SubClashRules),
		WithSUBClashRemoteDNS(SubClashRemoteDNS),
		WithSUBTitle(SubTitle),
		WithSUBSupportURL(SubSupportUrl),
		WithSUBProfileURL(SubProfileUrl),
		WithSUBProfileMode(SubProfileMode),
		WithSUBAnnounce(SubAnnounce),
		WithSUBEnableRouting(SubEnableRouting),
		WithSUBRoutingRules(SubRoutingRules),
		WithSUBHideSettings(SubHideSettings),
		WithSUBHappConfig(happCfg),
		WithSUBIncyConfig(incyCfg),
		WithSUBIncyEnableRouting(SubIncyEnableRouting),
		WithSUBIncyRoutingRules(SubIncyRoutingRules),
		WithSUBRateLimit(subRateLimiterInst, subRateTrustedCIDRs),
	)

	return engine, nil
}

// Init prepares the subscription handler for the panel to dispatch to.
func (s *Server) Init() error {
	subEnable, err := s.settingService.GetSubEnable()
	if err != nil {
		return err
	}
	s.handler = nil
	s.prefixes = nil
	if subEnable == false {
		return nil
	}

	linksPath, err := s.settingService.GetSubPath()
	if err != nil {
		return err
	}
	jsonPath, err := s.settingService.GetSubJsonPath()
	if err != nil {
		return err
	}
	clashPath, err := s.settingService.GetSubClashPath()
	if err != nil {
		return err
	}
	clashEnable, err := s.settingService.GetSubClashEnable()
	if err != nil {
		return err
	}

	engine, err := s.initRouter()
	if err != nil {
		return err
	}

	paths := []string{linksPath, jsonPath, clashPath}
	if clashEnable {
		paths = append(paths, "/mihomo/", "/clash-legacy/")
	}
	s.handler = engine
	s.prefixes = subscriptionPrefixes(paths...)
	return nil
}

func subscriptionPrefixes(paths ...string) []string {
	seen := make(map[string]struct{}, len(paths))
	prefixes := make([]string, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimRight(strings.TrimSpace(path), "/")
		if path == "" {
			continue
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		prefixes = append(prefixes, path)
	}
	return prefixes
}

// Matches reports whether the request belongs to a configured subscription path.
func (s *Server) Matches(r *http.Request) bool {
	if s == nil || s.handler == nil || r == nil {
		return false
	}
	path := r.URL.Path
	for _, prefix := range s.prefixes {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

// ServeHTTP forwards a matched request to the subscription router.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.handler == nil {
		http.NotFound(w, r)
		return
	}
	s.handler.ServeHTTP(w, r)
}

// Stop closes subscription controllers; HTTP draining is handled by the panel server.
func (s *Server) Stop() error {
	if s == nil {
		return nil
	}
	s.cancel()
	if s.sub != nil {
		s.sub.Close()
	}
	return nil
}

// StopWithContext matches the panel restart phase signature.
func (s *Server) StopWithContext(_ context.Context) error {
	return s.Stop()
}

// GetCtx returns the server's context for cancellation and deadline management.
func (s *Server) GetCtx() context.Context {
	return s.ctx
}
