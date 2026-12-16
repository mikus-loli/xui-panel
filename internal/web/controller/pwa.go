package controller

import (
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"
)

type pwaAsset struct {
	path        string
	contentType string
}

var distAssets = map[string]pwaAsset{
	"manifest.webmanifest": {path: "dist/manifest.webmanifest", contentType: "application/manifest+json; charset=utf-8"},
	"pwa-register.js":      {path: "dist/pwa-register.js", contentType: "application/javascript; charset=utf-8"},
	"service-worker.js":    {path: "dist/service-worker.js", contentType: "application/javascript; charset=utf-8"},
	"favicon.ico":          {path: "dist/favicon.ico", contentType: "image/x-icon"},
	"icons/3x-ui-16.png":   {path: "dist/icons/3x-ui-16.png", contentType: "image/png"},
	"icons/3x-ui-24.png":   {path: "dist/icons/3x-ui-24.png", contentType: "image/png"},
	"icons/3x-ui-32.png":   {path: "dist/icons/3x-ui-32.png", contentType: "image/png"},
	"icons/3x-ui-64.png":   {path: "dist/icons/3x-ui-64.png", contentType: "image/png"},
	"icons/3x-ui-192.png":  {path: "dist/icons/3x-ui-192.png", contentType: "image/png"},
	"icons/3x-ui-512.png":  {path: "dist/icons/3x-ui-512.png", contentType: "image/png"},
}

func serveDistAsset(c *gin.Context, assetName string) {
	asset, ok := distAssets[assetName]
	if !ok {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}

	body, err := fs.ReadFile(distFS, asset.path)
	if err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}

	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	c.Data(http.StatusOK, asset.contentType, body)
}

func ServePWAManifest(c *gin.Context) {
	serveDistAsset(c, "manifest.webmanifest")
}

func ServePWARegister(c *gin.Context) {
	serveDistAsset(c, "pwa-register.js")
}

func ServePWAServiceWorker(c *gin.Context) {
	serveDistAsset(c, "service-worker.js")
}

func ServePWAIcon(c *gin.Context) {
	serveDistAsset(c, "icons/"+c.Param("name"))
}

func ServeFavicon(c *gin.Context) {
	serveDistAsset(c, "favicon.ico")
}
