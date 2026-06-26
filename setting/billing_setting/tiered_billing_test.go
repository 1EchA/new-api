package billing_setting

import (
	"testing"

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
