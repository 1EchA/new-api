package billing_setting

import (
	"fmt"

	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/samber/lo"
)

const (
	BillingModeRatio      = "ratio"
	BillingModeTieredExpr = "tiered_expr"
	BillingModeField      = "billing_mode"
	BillingExprField      = "billing_expr"
)

// BillingSetting is managed by config.GlobalConfig.Register.
// DB keys: billing_setting.billing_mode, billing_setting.billing_expr
type BillingSetting struct {
	BillingMode map[string]string `json:"billing_mode"`
	BillingExpr map[string]string `json:"billing_expr"`
}

var defaultBillingMode = map[string]string{
	"seedance-2":                       BillingModeTieredExpr,
	"seedance-2-fast":                  BillingModeTieredExpr,
	"seedance-2-intl":                  BillingModeTieredExpr,
	"seedance-2-intl-fast":             BillingModeTieredExpr,
	"seedance-2-intl-xl":               BillingModeTieredExpr,
	"seedance-2-intl-xl-fast":          BillingModeTieredExpr,
	"seedance-2-official":              BillingModeTieredExpr,
	"seedance-2-official2":             BillingModeTieredExpr,
	"seedance-2-official2-fast":        BillingModeTieredExpr,
	"grok-imagine-video":               BillingModeTieredExpr,
	"grok-imagine-video-1.5-preview":   BillingModeTieredExpr,
	"seedance-2.0":                     BillingModeTieredExpr,
	"grok-imagine-video-1.5-preview-t": BillingModeTieredExpr,
	"grok-video-3-t":                   BillingModeTieredExpr,
	"omni-flash-t":                     BillingModeTieredExpr,
	"veo3.1-t":                         BillingModeTieredExpr,
	"veo3.1-fast-t":                    BillingModeTieredExpr,
	"veo3.1-pre-t":                     BillingModeTieredExpr,
}

var defaultBillingExpr = map[string]string{
	"seedance-2":                       `param("resolution") == "1080p" ? tier("1080p", ceil(param("duration") * 2.7)) : tier("480p/720p", param("duration") * 1.2)`,
	"seedance-2-fast":                  `tier("per_second", param("duration") * 1.2)`,
	"seedance-2-intl":                  `tier("per_second", param("duration") * 1.8)`,
	"seedance-2-intl-fast":             `tier("per_second", param("duration") * 1.8)`,
	"seedance-2-intl-xl":               `tier("per_second", param("duration") * 1.8)`,
	"seedance-2-intl-xl-fast":          `tier("per_second", param("duration") * 1.8)`,
	"seedance-2-official":              `param("resolution") == "1080p" ? tier("1080p", param("duration") * 4.2) : tier("480p/720p", param("duration") * 1.8)`,
	"seedance-2-official2":             `param("disable_safety_checker") == true && param("resolution") == "1080p" ? tier("1080p + disable_safety_checker", param("duration") * 6.0) : param("disable_safety_checker") == true ? tier("480p/720p + disable_safety_checker", param("duration") * 3.6) : param("resolution") == "1080p" ? tier("1080p", param("duration") * 4.2) : tier("480p/720p", param("duration") * 1.8)`,
	"seedance-2-official2-fast":        `tier("per_second", param("duration") * 1.8)`,
	"grok-imagine-video":               `tier("per_second", param("duration") * 0.2)`,
	"grok-imagine-video-1.5-preview":   `tier("per_second", param("duration") * 0.3)`,
	"seedance-2.0":                     `param("resolution") == "1080p" ? tier("1080p", param("duration") * 2.2) : param("resolution") == "720p" ? tier("720p", param("duration") * 0.88) : tier("480p", param("duration") * 0.44)`,
	"grok-imagine-video-1.5-preview-t": `tier(param("resolution"), 0.5)`,
	"grok-video-3-t":                   `tier(param("resolution"), 0.4)`,
	"omni-flash-t":                     `param("request_mode") == "edit" ? (param("resolution") == "4k" ? tier("edit-4k", 2.8) : param("resolution") == "1080p" ? tier("edit-1080p", 1.25) : tier("edit-720p", 1.05)) : (param("resolution") == "4k" ? tier("4k", 2.7) : param("resolution") == "1080p" ? tier("1080p", 0.95) : tier("720p", 0.75))`,
	"veo3.1-t":                         `param("resolution") == "4k" ? tier("4k", 9.0) : param("resolution") == "1080p" ? tier("1080p", 7.0) : tier("720p", 5.5)`,
	"veo3.1-fast-t":                    `param("resolution") == "4k" ? tier("4k", 2.1) : param("resolution") == "1080p" ? tier("1080p", 0.75) : tier("720p", 0.55)`,
	"veo3.1-pre-t":                     `param("resolution") == "4k" ? tier("4k", 2.1) : param("resolution") == "1080p" ? tier("1080p", 0.55) : tier("720p", 0.45)`,
}

var billingSetting = BillingSetting{
	BillingMode: make(map[string]string),
	BillingExpr: make(map[string]string),
}

func init() {
	config.GlobalConfig.Register("billing_setting", &billingSetting)
}

// ---------------------------------------------------------------------------
// Read accessors (hot path, must be fast)
// ---------------------------------------------------------------------------

func GetBillingMode(model string) string {
	if mode, ok := billingSetting.BillingMode[model]; ok {
		return mode
	}
	if mode, ok := defaultBillingMode[model]; ok {
		return mode
	}
	return BillingModeRatio
}

func GetBillingExpr(model string) (string, bool) {
	expr, ok := billingSetting.BillingExpr[model]
	if ok {
		return expr, true
	}
	expr, ok = defaultBillingExpr[model]
	return expr, ok
}

func GetBillingModeCopy() map[string]string {
	return lo.Assign(defaultBillingMode, billingSetting.BillingMode)
}

func GetBillingExprCopy() map[string]string {
	return lo.Assign(defaultBillingExpr, billingSetting.BillingExpr)
}

func GetPricingSyncData(base map[string]any) map[string]any {
	extra := make(map[string]any, 2)
	if modes := GetBillingModeCopy(); len(modes) > 0 {
		extra[BillingModeField] = modes
	}
	if exprs := GetBillingExprCopy(); len(exprs) > 0 {
		extra[BillingExprField] = exprs
	}
	return lo.Assign(base, extra)
}

// ---------------------------------------------------------------------------
// Smoke test (called externally for validation before save)
// ---------------------------------------------------------------------------

func SmokeTestExpr(exprStr string) error {
	return smokeTestExpr(exprStr)
}

func smokeTestExpr(exprStr string) error {
	vectors := []billingexpr.TokenParams{
		{P: 0, C: 0, Len: 0},
		{P: 1000, C: 1000, Len: 1000},
		{P: 100000, C: 100000, Len: 100000},
		{P: 1000000, C: 1000000, Len: 1000000},
	}
	requests := []billingexpr.RequestInput{
		{},
		{
			Headers: map[string]string{
				"anthropic-beta": "fast-mode-2026-02-01",
			},
			Body: []byte(`{"service_tier":"fast","stream_options":{"include_usage":true},"messages":[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21]}`),
		},
	}

	for _, v := range vectors {
		for _, request := range requests {
			result, _, err := billingexpr.RunExprWithRequest(exprStr, v, request)
			if err != nil {
				return fmt.Errorf("vector {p=%g, c=%g}: run failed: %w", v.P, v.C, err)
			}
			if result < 0 {
				return fmt.Errorf("vector {p=%g, c=%g}: result %f < 0", v.P, v.C, result)
			}
		}
	}
	return nil
}
