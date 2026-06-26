package service

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestShouldCopyMediaProxyHeaderBlocksUpstreamIdentityHeaders(t *testing.T) {
	require.False(t, ShouldCopyMediaProxyHeader(nil, "Set-Cookie", []string{"a=b"}))
	require.False(t, ShouldCopyMediaProxyHeader(nil, "Cf-Ray", []string{"abc"}))
	require.False(t, ShouldCopyMediaProxyHeader(nil, "Server", []string{"cloudflare"}))
	require.False(t, ShouldCopyMediaProxyHeader(nil, "Server-Timing", []string{"cfCacheStatus"}))
}

func TestShouldCopyMediaProxyHeaderKeepsSafeMediaHeaders(t *testing.T) {
	require.True(t, ShouldCopyMediaProxyHeader(nil, "Content-Type", []string{"video/mp4"}))
	require.True(t, ShouldCopyMediaProxyHeader(nil, "Accept-Ranges", []string{"bytes"}))
	require.True(t, ShouldCopyMediaProxyHeader(nil, "Etag", []string{"abc"}))
}

func TestShouldCopyMediaProxyHeaderStillCapturesUpstreamRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	require.False(t, ShouldCopyMediaProxyHeader(c, "X-Oneapi-Request-Id", []string{"upstream-id"}))
	value, exists := c.Get(common.UpstreamRequestIdKey)
	require.True(t, exists)
	require.Equal(t, "upstream-id", value)
}
