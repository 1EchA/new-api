package controller

import (
	"fmt"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

func imageProxyError(c *gin.Context, status int, errType, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"message": message,
			"type":    errType,
		},
	})
}

func ImageProxy(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		imageProxyError(c, http.StatusBadRequest, "invalid_request_error", "token is required")
		return
	}

	payload, err := service.ParseSignedImageToken(token)
	if err != nil {
		imageProxyError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}

	switch payload.Kind {
	case "asset":
		meta, reader, err := service.LoadStoredImageAsset(c.Request.Context(), payload.AssetID)
		if err != nil {
			imageProxyError(c, http.StatusNotFound, "invalid_request_error", "image asset not found")
			return
		}
		defer reader.Close()
		c.Header("Content-Type", meta.ContentType)
		c.Header("Cache-Control", "public, max-age=86400")
		c.Status(http.StatusOK)
		if _, err := io.Copy(c.Writer, reader); err != nil {
			logger.LogError(c.Request.Context(), fmt.Sprintf("failed to stream stored image %s: %s", payload.AssetID, err.Error()))
		}
		return
	case "upstream":
		channel, err := model.CacheGetChannel(payload.ChannelID)
		if err != nil || channel == nil {
			imageProxyError(c, http.StatusBadGateway, "server_error", "failed to retrieve channel information")
			return
		}
		resp, err := service.DownloadURLWithProxy(payload.URL, channel.GetSetting().Proxy, "image_proxy_fetch")
		if err != nil {
			logger.LogError(c.Request.Context(), fmt.Sprintf("failed to fetch image from %s: %s", payload.URL, err.Error()))
			imageProxyError(c, http.StatusBadGateway, "server_error", "failed to fetch image content")
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			imageProxyError(c, http.StatusBadGateway, "server_error", fmt.Sprintf("upstream service returned status %d", resp.StatusCode))
			return
		}
		for key, values := range resp.Header {
			if !service.ShouldCopyMediaProxyHeader(c, key, values) {
				continue
			}
			for _, value := range values {
				c.Writer.Header().Add(key, value)
			}
		}
		c.Writer.Header().Set("Cache-Control", "public, max-age=86400")
		c.Writer.WriteHeader(resp.StatusCode)
		if _, err := io.Copy(c.Writer, resp.Body); err != nil {
			logger.LogError(c.Request.Context(), fmt.Sprintf("failed to stream image content: %s", err.Error()))
		}
		return
	default:
		imageProxyError(c, http.StatusBadRequest, "invalid_request_error", "unsupported image token kind")
	}
}
