package service

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"golang.org/x/net/proxy"
)

var (
	httpClient           *http.Client
	http1Client          *http.Client
	proxyClientLock      sync.Mutex
	proxyClients         = make(map[string]*http.Client)
	http1ProxyClients    = make(map[string]*http.Client)
	relayHTTP1ChannelIDs = make(map[int]struct{})
)

func newHTTPTransport() *http.Transport {
	return &http.Transport{
		MaxIdleConns:          common.RelayMaxIdleConns,
		MaxIdleConnsPerHost:   common.RelayMaxIdleConnsPerHost,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     true,
	}
}

func newHTTP1Transport() *http.Transport {
	transport := newHTTPTransport()
	transport.ForceAttemptHTTP2 = false
	// An empty TLSNextProto map disables the automatic HTTP/2 upgrade. Merely
	// setting ForceAttemptHTTP2=false is not a sufficiently explicit contract
	// for a provider-specific HTTP/1.1 experiment.
	transport.TLSNextProto = make(map[string]func(string, *tls.Conn) http.RoundTripper)
	// Zero means no active per-host connection cap. Upload-heavy channels can
	// create independent HTTP/1.1 connections at peak concurrency instead of
	// moving the queue from one HTTP/2 socket into this process.
	transport.MaxConnsPerHost = 0
	return transport
}

func parseChannelIDSet(raw string) map[int]struct{} {
	ids := make(map[int]struct{})
	for _, item := range strings.Split(raw, ",") {
		id, err := strconv.Atoi(strings.TrimSpace(item))
		if err == nil && id > 0 {
			ids[id] = struct{}{}
		}
	}
	return ids
}

func relayClient(transport *http.Transport) *http.Client {
	if common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig
	}
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: checkRedirect,
	}
	if common.RelayTimeout > 0 {
		client.Timeout = time.Duration(common.RelayTimeout) * time.Second
	}
	return client
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	fetchSetting := system_setting.GetFetchSetting()
	urlStr := req.URL.String()
	if err := common.ValidateURLWithFetchSetting(urlStr, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, fetchSetting.ApplyIPFilterForDomain); err != nil {
		return fmt.Errorf("redirect to %s blocked: %v", urlStr, err)
	}
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	return nil
}

func InitHttpClient() {
	relayHTTP1ChannelIDs = parseChannelIDSet(os.Getenv("RELAY_HTTP1_CHANNEL_IDS"))
	transport := newHTTPTransport()
	transport.Proxy = http.ProxyFromEnvironment
	httpClient = relayClient(transport)
	http1Transport := newHTTP1Transport()
	http1Transport.Proxy = http.ProxyFromEnvironment
	http1Client = relayClient(http1Transport)
}

func GetHttpClient() *http.Client {
	return httpClient
}

// GetHttpClientWithProxy returns the default client or a proxy-enabled one when proxyURL is provided.
func GetHttpClientWithProxy(proxyURL string) (*http.Client, error) {
	if proxyURL == "" {
		return GetHttpClient(), nil
	}
	return NewProxyHttpClient(proxyURL)
}

// GetHttpClientForChannel returns an opt-in HTTP/1.1 client for channels named
// in RELAY_HTTP1_CHANNEL_IDS. The default remains the shared HTTP/2-capable
// client so a transport experiment cannot affect unrelated providers.
func GetHttpClientForChannel(channelID int, proxyURL string) (*http.Client, error) {
	if _, ok := relayHTTP1ChannelIDs[channelID]; ok {
		if proxyURL == "" {
			return http1Client, nil
		}
		return newProxyHttpClient(proxyURL, true)
	}
	return GetHttpClientWithProxy(proxyURL)
}

// ResetProxyClientCache 清空代理客户端缓存，确保下次使用时重新初始化
func ResetProxyClientCache() {
	proxyClientLock.Lock()
	defer proxyClientLock.Unlock()
	for _, client := range proxyClients {
		if transport, ok := client.Transport.(*http.Transport); ok && transport != nil {
			transport.CloseIdleConnections()
		}
	}
	for _, client := range http1ProxyClients {
		if transport, ok := client.Transport.(*http.Transport); ok && transport != nil {
			transport.CloseIdleConnections()
		}
	}
	proxyClients = make(map[string]*http.Client)
	http1ProxyClients = make(map[string]*http.Client)
}

// NewProxyHttpClient 创建支持代理的 HTTP 客户端
func NewProxyHttpClient(proxyURL string) (*http.Client, error) {
	return newProxyHttpClient(proxyURL, false)
}

func newProxyHttpClient(proxyURL string, forceHTTP1 bool) (*http.Client, error) {
	if proxyURL == "" {
		if forceHTTP1 && http1Client != nil {
			return http1Client, nil
		}
		if client := GetHttpClient(); client != nil {
			return client, nil
		}
		return http.DefaultClient, nil
	}

	proxyClientLock.Lock()
	cache := proxyClients
	if forceHTTP1 {
		cache = http1ProxyClients
	}
	if client, ok := cache[proxyURL]; ok {
		proxyClientLock.Unlock()
		return client, nil
	}
	proxyClientLock.Unlock()

	parsedURL, err := url.Parse(proxyURL)
	if err != nil {
		return nil, err
	}

	switch parsedURL.Scheme {
	case "http", "https":
		transport := newHTTPTransport()
		if forceHTTP1 {
			transport = newHTTP1Transport()
		}
		transport.Proxy = http.ProxyURL(parsedURL)
		if common.TLSInsecureSkipVerify {
			transport.TLSClientConfig = common.InsecureTLSConfig
		}
		client := relayClient(transport)
		proxyClientLock.Lock()
		cache = proxyClients
		if forceHTTP1 {
			cache = http1ProxyClients
		}
		cache[proxyURL] = client
		proxyClientLock.Unlock()
		return client, nil

	case "socks5", "socks5h":
		// 获取认证信息
		var auth *proxy.Auth
		if parsedURL.User != nil {
			auth = &proxy.Auth{
				User:     parsedURL.User.Username(),
				Password: "",
			}
			if password, ok := parsedURL.User.Password(); ok {
				auth.Password = password
			}
		}

		// 创建 SOCKS5 代理拨号器
		// proxy.SOCKS5 使用 tcp 参数，所有 TCP 连接包括 DNS 查询都将通过代理进行。行为与 socks5h 相同
		dialer, err := proxy.SOCKS5("tcp", parsedURL.Host, auth, proxy.Direct)
		if err != nil {
			return nil, err
		}

		transport := newHTTPTransport()
		if forceHTTP1 {
			transport = newHTTP1Transport()
		}
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.Dial(network, addr)
		}
		if common.TLSInsecureSkipVerify {
			transport.TLSClientConfig = common.InsecureTLSConfig
		}

		client := relayClient(transport)
		proxyClientLock.Lock()
		cache = proxyClients
		if forceHTTP1 {
			cache = http1ProxyClients
		}
		cache[proxyURL] = client
		proxyClientLock.Unlock()
		return client, nil

	default:
		return nil, fmt.Errorf("unsupported proxy scheme: %s, must be http, https, socks5 or socks5h", parsedURL.Scheme)
	}
}
