package billing_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/stretchr/testify/require"
)

func TestSeedanceDefaultsRemainAvailableWithoutDBOption(t *testing.T) {
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		saved[key] = value
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
	})

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{}`,
		"billing_setting.billing_expr": `{}`,
	}))

	require.Equal(t, BillingModeTieredExpr, GetBillingMode("seedance-2"))
	expr, ok := GetBillingExpr("seedance-2")
	require.True(t, ok)
	require.Contains(t, expr, `param("duration") * 1.2`)
}

func TestDBOverrideWinsOverSeedanceDefault(t *testing.T) {
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		saved[key] = value
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
	})

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{"seedance-2":"tiered_expr"}`,
		"billing_setting.billing_expr": `{"seedance-2":"tier(\"override\", param(\"duration\") * 9.9)"}`,
	}))

	expr, ok := GetBillingExpr("seedance-2")
	require.True(t, ok)
	require.Equal(t, `tier("override", param("duration") * 9.9)`, expr)
}

func TestGrokVideoDefaultsRemainAvailableWithoutDBOption(t *testing.T) {
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		saved[key] = value
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
	})

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{}`,
		"billing_setting.billing_expr": `{}`,
	}))

	require.Equal(t, BillingModeTieredExpr, GetBillingMode("grok-imagine-video-1.5-preview"))
	expr, ok := GetBillingExpr("grok-imagine-video-1.5-preview")
	require.True(t, ok)
	require.Contains(t, expr, `param("duration") * 0.3`)
}

func TestSeedance20DefaultsUseResolutionSalePrices(t *testing.T) {
	saved := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		saved[key] = value
		return nil
	}))
	t.Cleanup(func() {
		require.NoError(t, config.GlobalConfig.LoadFromDB(saved))
	})

	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{
		"billing_setting.billing_mode": `{}`,
		"billing_setting.billing_expr": `{}`,
	}))

	require.Equal(t, BillingModeTieredExpr, GetBillingMode("seedance-2.0"))
	expr, ok := GetBillingExpr("seedance-2.0")
	require.True(t, ok)
	require.Contains(t, expr, `param("duration") * 0.44`)
	require.Contains(t, expr, `param("duration") * 0.88`)
	require.Contains(t, expr, `param("duration") * 2.2`)
	require.Equal(t, BillingModeRatio, GetBillingMode("seedance-2.0-fast"))
	require.Equal(t, BillingModeRatio, GetBillingMode("seedance-2.0-mini"))

	tests := []struct {
		model        string
		request      string
		expected     float64
		expectedTier string
	}{
		{"seedance-2.0", `{"duration":4,"resolution":"480p"}`, 1.76, "480p"},
		{"seedance-2.0", `{"duration":4,"resolution":"720p"}`, 3.52, "720p"},
		{"seedance-2.0", `{"duration":4,"resolution":"1080p"}`, 8.8, "1080p"},
	}
	for _, test := range tests {
		expr, ok := GetBillingExpr(test.model)
		require.True(t, ok)
		cost, trace, err := billingexpr.RunExprWithRequest(expr, billingexpr.TokenParams{}, billingexpr.RequestInput{
			Body: []byte(test.request),
		})
		require.NoError(t, err)
		require.InDelta(t, test.expected, cost, 0.000001)
		require.Equal(t, test.expectedTier, trace.MatchedTier)
	}
}
