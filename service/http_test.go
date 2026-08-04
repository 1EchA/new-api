package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestNewHTTPTransportUsesSafeConnectionTimeouts(t *testing.T) {
	transport := newHTTPTransport()
	require.True(t, transport.ForceAttemptHTTP2)
	require.Equal(t, 90*time.Second, transport.IdleConnTimeout)
	require.Equal(t, 10*time.Second, transport.TLSHandshakeTimeout)
	require.Equal(t, time.Second, transport.ExpectContinueTimeout)
}

func TestNewHTTP1TransportDisablesHTTP2WithoutCappingActiveConnections(t *testing.T) {
	transport := newHTTP1Transport()
	require.False(t, transport.ForceAttemptHTTP2)
	require.NotNil(t, transport.TLSNextProto)
	require.Empty(t, transport.TLSNextProto)
	require.Zero(t, transport.MaxConnsPerHost)
	require.Equal(t, common.RelayMaxIdleConnsPerHost, transport.MaxIdleConnsPerHost)
}

func TestRelayClientPreservesTransportRouting(t *testing.T) {
	transport := newHTTPTransport()
	require.Nil(t, transport.Proxy)

	client := relayClient(transport)
	require.Same(t, transport, client.Transport)
	require.Nil(t, transport.Proxy)
}

func TestParseChannelIDSetIgnoresInvalidEntries(t *testing.T) {
	ids := parseChannelIDSet("29, 14,invalid,0,-1,29")
	require.Equal(t, map[int]struct{}{14: {}, 29: {}}, ids)
}

func TestGetHttpClientForChannelUsesOptInHTTP1Transport(t *testing.T) {
	t.Cleanup(func() {
		ResetProxyClientCache()
		InitHttpClient()
	})
	t.Setenv("RELAY_HTTP1_CHANNEL_IDS", "29")
	InitHttpClient()

	http1, err := GetHttpClientForChannel(29, "")
	require.NoError(t, err)
	http2, err := GetHttpClientForChannel(14, "")
	require.NoError(t, err)
	require.NotSame(t, http1, http2)

	http1Transport, ok := http1.Transport.(*http.Transport)
	require.True(t, ok)
	require.False(t, http1Transport.ForceAttemptHTTP2)
	require.Zero(t, http1Transport.MaxConnsPerHost)

	http2Transport, ok := http2.Transport.(*http.Transport)
	require.True(t, ok)
	require.True(t, http2Transport.ForceAttemptHTTP2)
}

func TestGetHttpClientForChannelKeepsProxyCachesSeparatedByProtocol(t *testing.T) {
	t.Cleanup(func() {
		ResetProxyClientCache()
		InitHttpClient()
	})
	t.Setenv("RELAY_HTTP1_CHANNEL_IDS", "29")
	InitHttpClient()
	ResetProxyClientCache()

	const proxyURL = "http://127.0.0.1:18080"
	http1, err := GetHttpClientForChannel(29, proxyURL)
	require.NoError(t, err)
	http2, err := GetHttpClientForChannel(14, proxyURL)
	require.NoError(t, err)
	require.NotSame(t, http1, http2)
	require.False(t, http1.Transport.(*http.Transport).ForceAttemptHTTP2)
	require.True(t, http2.Transport.(*http.Transport).ForceAttemptHTTP2)
}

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
