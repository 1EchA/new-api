package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

const (
	imageDeliveryKindUpstream = "upstream"
	imageDeliveryKindAsset    = "asset"
)

type signedImagePayload struct {
	Kind      string `json:"kind"`
	URL       string `json:"url,omitempty"`
	AssetID   string `json:"asset_id,omitempty"`
	ChannelID int    `json:"channel_id,omitempty"`
	ExpiresAt int64  `json:"exp"`
}

type StoredImageAsset struct {
	AssetID      string `json:"asset_id"`
	FilePath     string `json:"file_path"`
	ContentType  string `json:"content_type"`
	SourceURL    string `json:"source_url,omitempty"`
	ChannelID    int    `json:"channel_id,omitempty"`
	CreatedAt    int64  `json:"created_at"`
	ContentBytes int64  `json:"content_bytes"`
}

type ImageAssetStore interface {
	SaveFromURL(ctx context.Context, imageURL string, channelID int, proxyURL string) (*StoredImageAsset, error)
	Load(ctx context.Context, assetID string) (*StoredImageAsset, io.ReadCloser, error)
}

type localImageAssetStore struct {
	baseDir string
}

func RewriteImageResponse(ctx context.Context, info *relaycommon.RelayInfo, responseBody []byte) ([]byte, error) {
	if info == nil {
		return responseBody, nil
	}

	imageReq, ok := info.Request.(*dto.ImageRequest)
	if !ok {
		return responseBody, nil
	}

	var imageResp dto.ImageResponse
	if err := common.Unmarshal(responseBody, &imageResp); err != nil {
		return responseBody, nil
	}
	if len(imageResp.Data) == 0 {
		return responseBody, nil
	}

	responseFormat := strings.TrimSpace(strings.ToLower(imageReq.ResponseFormat))
	deliverySetting := system_setting.GetImageDeliverySetting()

	for i := range imageResp.Data {
		item := &imageResp.Data[i]
		if strings.TrimSpace(item.Url) == "" {
			continue
		}

		if responseFormat == "b64_json" || responseFormat == "base64" {
			_, b64, err := GetImageFromURLWithProxy(item.Url, info.ChannelSetting.Proxy)
			if err != nil {
				return nil, err
			}
			item.B64Json = b64
			item.Url = ""
			continue
		}

		switch strings.TrimSpace(strings.ToLower(deliverySetting.Mode)) {
		case system_setting.ImageDeliveryModeProxy:
			item.Url = BuildSignedImageProxyURL(item.Url, info.ChannelId, deliverySetting.ProxyTTLSeconds)
		case system_setting.ImageDeliveryModeStorage:
			stored, err := SaveImageToConfiguredStore(ctx, item.Url, info.ChannelId, info.ChannelSetting.Proxy)
			if err != nil {
				item.Url = BuildSignedImageProxyURL(item.Url, info.ChannelId, deliverySetting.ProxyTTLSeconds)
				continue
			}
			item.Url = BuildSignedImageAssetURL(stored.AssetID, info.ChannelId, deliverySetting.ProxyTTLSeconds)
		}
	}

	return common.Marshal(imageResp)
}

func BuildSignedImageProxyURL(imageURL string, channelID int, ttlSeconds int) string {
	return buildSignedImageURL(signedImagePayload{
		Kind:      imageDeliveryKindUpstream,
		URL:       imageURL,
		ChannelID: channelID,
		ExpiresAt: time.Now().Add(time.Duration(normalizeImageDeliveryTTL(ttlSeconds)) * time.Second).Unix(),
	})
}

func BuildSignedImageAssetURL(assetID string, channelID int, ttlSeconds int) string {
	return buildSignedImageURL(signedImagePayload{
		Kind:      imageDeliveryKindAsset,
		AssetID:   assetID,
		ChannelID: channelID,
		ExpiresAt: time.Now().Add(time.Duration(normalizeImageDeliveryTTL(ttlSeconds)) * time.Second).Unix(),
	})
}

func ParseSignedImageToken(token string) (*signedImagePayload, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid image token")
	}

	payloadRaw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("decode image token payload: %w", err)
	}
	expectedSig := common.GenerateHMAC(string(payloadRaw))
	if !strings.EqualFold(expectedSig, parts[1]) {
		return nil, errors.New("invalid image token signature")
	}

	var payload signedImagePayload
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		return nil, fmt.Errorf("parse image token payload: %w", err)
	}
	if payload.ExpiresAt > 0 && time.Now().Unix() > payload.ExpiresAt {
		return nil, errors.New("image token expired")
	}
	if payload.Kind == "" {
		return nil, errors.New("invalid image token kind")
	}
	return &payload, nil
}

func GetImageFromURLWithProxy(imageURL string, proxyURL string) (mimeType string, data string, err error) {
	resp, err := DownloadURLWithProxy(imageURL, proxyURL, "image_delivery_b64")
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("failed to download image: HTTP %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType != "application/octet-stream" && !strings.HasPrefix(contentType, "image/") {
		return "", "", fmt.Errorf("invalid content type: %s, required image/*", contentType)
	}

	maxImageSize := int64(32 * 1024 * 1024)
	buffer, err := io.ReadAll(io.LimitReader(resp.Body, maxImageSize+1))
	if err != nil {
		return "", "", fmt.Errorf("failed to read image data: %w", err)
	}
	if int64(len(buffer)) > maxImageSize {
		return "", "", fmt.Errorf("image size exceeds maximum allowed size of %d bytes", maxImageSize)
	}

	data = base64.StdEncoding.EncodeToString(buffer)
	mimeType = contentType
	if mimeType == "application/octet-stream" {
		_, format, _, decodeErr := DecodeBase64ImageData(data)
		if decodeErr != nil {
			return "", "", decodeErr
		}
		mimeType = "image/" + format
	}
	return mimeType, data, nil
}

func DownloadURLWithProxy(originURL string, proxyURL string, reason ...string) (*http.Response, error) {
	if system_setting.EnableWorker() {
		return DoDownloadRequest(originURL, reason...)
	}

	fetchSetting := system_setting.GetFetchSetting()
	if err := common.ValidateURLWithFetchSetting(originURL, fetchSetting.EnableSSRFProtection, fetchSetting.AllowPrivateIp, fetchSetting.DomainFilterMode, fetchSetting.IpFilterMode, fetchSetting.DomainList, fetchSetting.IpList, fetchSetting.AllowedPorts, fetchSetting.ApplyIPFilterForDomain); err != nil {
		return nil, fmt.Errorf("request reject: %v", err)
	}

	client, err := GetHttpClientWithProxy(strings.TrimSpace(proxyURL))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, originURL, nil)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}

func SaveImageToConfiguredStore(ctx context.Context, imageURL string, channelID int, proxyURL string) (*StoredImageAsset, error) {
	driver := strings.TrimSpace(strings.ToLower(system_setting.GetImageDeliverySetting().StorageDriver))
	if driver == "" {
		driver = "local"
	}

	var store ImageAssetStore
	switch driver {
	case "local":
		store = newLocalImageAssetStore(system_setting.GetImageDeliverySetting().LocalPath)
	default:
		return nil, fmt.Errorf("unsupported image storage driver: %s", driver)
	}

	return store.SaveFromURL(ctx, imageURL, channelID, proxyURL)
}

func LoadStoredImageAsset(ctx context.Context, assetID string) (*StoredImageAsset, io.ReadCloser, error) {
	store := newLocalImageAssetStore(system_setting.GetImageDeliverySetting().LocalPath)
	return store.Load(ctx, assetID)
}

func newLocalImageAssetStore(basePath string) *localImageAssetStore {
	if strings.TrimSpace(basePath) == "" {
		basePath = filepath.Join(common.GetDiskCachePath(), "image-assets")
	}
	return &localImageAssetStore{baseDir: basePath}
}

func (s *localImageAssetStore) SaveFromURL(_ context.Context, imageURL string, channelID int, proxyURL string) (*StoredImageAsset, error) {
	resp, err := DownloadURLWithProxy(imageURL, proxyURL, "image_delivery_store")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to download image: HTTP %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 32*1024*1024 {
		return nil, fmt.Errorf("image size exceeds maximum allowed size")
	}

	assetID := uuid.NewString()
	ext := guessImageExtension(contentType, imageURL)
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return nil, err
	}

	filePath := filepath.Join(s.baseDir, assetID+ext)
	if err := os.WriteFile(filePath, data, 0o644); err != nil {
		return nil, err
	}

	meta := &StoredImageAsset{
		AssetID:      assetID,
		FilePath:     filePath,
		ContentType:  contentType,
		SourceURL:    imageURL,
		ChannelID:    channelID,
		CreatedAt:    time.Now().Unix(),
		ContentBytes: int64(len(data)),
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(s.baseDir, assetID+".json"), metaBytes, 0o644); err != nil {
		return nil, err
	}
	return meta, nil
}

func (s *localImageAssetStore) Load(_ context.Context, assetID string) (*StoredImageAsset, io.ReadCloser, error) {
	metaPath := filepath.Join(s.baseDir, assetID+".json")
	metaBytes, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, nil, os.ErrNotExist
	}
	var meta StoredImageAsset
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return nil, nil, err
	}
	reader, err := os.Open(meta.FilePath)
	if err != nil {
		return nil, nil, err
	}
	return &meta, reader, nil
}

func buildSignedImageURL(payload signedImagePayload) string {
	baseURL := strings.TrimSuffix(system_setting.ServerAddress, "/")
	if baseURL == "" {
		baseURL = "http://localhost:3000"
	}
	body, _ := json.Marshal(payload)
	encoded := base64.RawURLEncoding.EncodeToString(body)
	sig := common.GenerateHMAC(string(body))
	return fmt.Sprintf("%s/v1/images/content/%s.%s", baseURL, encoded, sig)
}

func normalizeImageDeliveryTTL(ttlSeconds int) int {
	if ttlSeconds <= 0 {
		return 3600
	}
	return ttlSeconds
}

func guessImageExtension(contentType, sourceURL string) string {
	if exts, err := mime.ExtensionsByType(contentType); err == nil && len(exts) > 0 {
		return exts[0]
	}
	if u, err := url.Parse(sourceURL); err == nil {
		if ext := filepath.Ext(u.Path); ext != "" {
			return ext
		}
	}
	return ".bin"
}
