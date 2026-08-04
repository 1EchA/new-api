package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRedactSeedanceResponseBodyRemovesPrivateIdentifiersAndResultURL(t *testing.T) {
	redacted := redactSeedanceResponseBody([]byte(`{
		"task_id":"videotask_private",
		"status":"succeeded",
		"model":"seedance-2.0",
		"billing":{"status":"settled"},
		"result":{
			"object":"video",
			"video_url":"https://upstream.example/private.mp4"
		}
	}`))

	require.JSONEq(t, `{
		"status":"succeeded",
		"model":"seedance-2.0",
		"result":{"object":"video"}
	}`, string(redacted))
	require.NotContains(t, string(redacted), "videotask_private")
	require.NotContains(t, string(redacted), "upstream.example")
}

func TestRedactSeedanceResponseBodyDoesNotEchoMalformedPayload(t *testing.T) {
	redacted := redactSeedanceResponseBody([]byte(`https://upstream.example/private.mp4`))
	require.JSONEq(t, `{"status":"unknown"}`, string(redacted))
}
