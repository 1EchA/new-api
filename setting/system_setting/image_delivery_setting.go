package system_setting

import "github.com/QuantumNous/new-api/setting/config"

const (
	ImageDeliveryModePassthrough = "passthrough"
	ImageDeliveryModeProxy       = "proxy"
	ImageDeliveryModeStorage     = "storage"
)

type ImageDeliverySetting struct {
	Mode                   string `json:"mode"`
	ProxyTTLSeconds        int    `json:"proxy_ttl_seconds"`
	StorageDriver          string `json:"storage_driver"`
	LocalPath              string `json:"local_path"`
	CleanupEnabled         bool   `json:"cleanup_enabled"`
	CleanupIntervalSeconds int    `json:"cleanup_interval_seconds"`
	RetentionHours         int    `json:"retention_hours"`
	MaxTotalBytes          int64  `json:"max_total_bytes"`
}

var defaultImageDeliverySetting = ImageDeliverySetting{
	Mode:                   ImageDeliveryModePassthrough,
	ProxyTTLSeconds:        3600,
	StorageDriver:          "local",
	LocalPath:              "",
	CleanupEnabled:         true,
	CleanupIntervalSeconds: 1800,
	RetentionHours:         72,
	MaxTotalBytes:          20 * 1024 * 1024 * 1024,
}

func init() {
	config.GlobalConfig.Register("image_delivery_setting", &defaultImageDeliverySetting)
}

func GetImageDeliverySetting() *ImageDeliverySetting {
	return &defaultImageDeliverySetting
}
