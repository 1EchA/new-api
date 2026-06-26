package dto

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestImageResponseKeepsUsage(t *testing.T) {
	body := []byte(`{
		"created": 1781803308,
		"data": [{"url": "", "b64_json": "abc", "revised_prompt": "portrait"}],
		"usage": {"prompt_tokens": 19, "completion_tokens": 734, "total_tokens": 753}
	}`)

	var resp ImageResponse
	require.NoError(t, common.Unmarshal(body, &resp))
	require.NotNil(t, resp.Usage)
	require.Equal(t, 19, resp.Usage.PromptTokens)
	require.Equal(t, 734, resp.Usage.CompletionTokens)
	require.Equal(t, 753, resp.Usage.TotalTokens)

	encoded, err := common.Marshal(resp)
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"usage"`)
	require.Contains(t, string(encoded), `"prompt_tokens":19`)
	require.Contains(t, string(encoded), `"completion_tokens":734`)
}
