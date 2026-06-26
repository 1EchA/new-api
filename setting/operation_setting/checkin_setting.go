package operation_setting

import (
	"strings"

	"github.com/QuantumNous/new-api/setting/config"
)

// CheckinSetting 签到功能配置
type CheckinSetting struct {
	Enabled       bool     `json:"enabled"`        // 是否启用签到功能
	MinQuota      int      `json:"min_quota"`      // 签到最小额度奖励
	MaxQuota      int      `json:"max_quota"`      // 签到最大额度奖励
	AllowedGroups []string `json:"allowed_groups"` // 允许签到的用户分组
}

// 默认配置
var checkinSetting = CheckinSetting{
	Enabled:       false, // 默认关闭
	MinQuota:      250000, // 默认固定奖励 0.5 USD
	MaxQuota:      250000, // 默认固定奖励 0.5 USD
	AllowedGroups: []string{"vip1"},
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("checkin_setting", &checkinSetting)
}

// GetCheckinSetting 获取签到配置
func GetCheckinSetting() *CheckinSetting {
	return &checkinSetting
}

// IsCheckinEnabled 是否启用签到功能
func IsCheckinEnabled() bool {
	return checkinSetting.Enabled
}

// GetCheckinQuotaRange 获取签到额度范围
func GetCheckinQuotaRange() (min, max int) {
	return checkinSetting.MinQuota, checkinSetting.MaxQuota
}

// GetCheckinAllowedGroups 获取允许签到的用户分组。返回副本，避免调用方改写全局配置。
func GetCheckinAllowedGroups() []string {
	groups := make([]string, 0, len(checkinSetting.AllowedGroups))
	for _, group := range checkinSetting.AllowedGroups {
		group = strings.TrimSpace(group)
		if group != "" {
			groups = append(groups, group)
		}
	}
	return groups
}

func IsCheckinGroupAllowed(group string) bool {
	allowedGroups := GetCheckinAllowedGroups()
	if len(allowedGroups) == 0 {
		return false
	}

	group = strings.TrimSpace(group)
	for _, allowedGroup := range allowedGroups {
		if group == allowedGroup {
			return true
		}
	}
	return false
}
