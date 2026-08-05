package seedance

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func seedanceTestContext(t *testing.T, body string) (*gin.Context, *relaycommon.RelayInfo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{
		RequestHeaders: map[string]string{"Content-Type": "application/json"},
		ChannelMeta:    &relaycommon.ChannelMeta{},
		TaskRelayInfo:  &relaycommon.TaskRelayInfo{},
	}
	return ctx, info
}

func TestValidateRequestNormalizesAliasesAndBillingInput(t *testing.T) {
	ctx, info := seedanceTestContext(t, `{
		"model":"seedance-2.0",
		"prompt":"test prompt",
		"duration":6,
		"resolution":"1080P",
		"aspect_ratio":"16:9",
		"image_url":{"url":"https://assets.example.com/first.png"},
		"image_tail":"https://assets.example.com/last.png",
		"images":["https://assets.example.com/ref-1.png",{"url":"https://assets.example.com/ref-2.png"}],
		"video":["https://assets.example.com/ref-1.mp4","https://assets.example.com/ref-2.mp4"],
		"audio":["https://assets.example.com/ref-1.mp3",{"url":"https://assets.example.com/ref-2.wav"}],
		"with_audio":false,
		"generate_audio":true
	}`)

	adaptor := &TaskAdaptor{}
	taskErr := adaptor.ValidateRequestAndSetAction(ctx, info)
	require.Nil(t, taskErr)
	require.NotNil(t, info.BillingRequestInput)
	require.JSONEq(t, `{
		"model":"seedance-2.0",
		"prompt":"test prompt",
		"duration":6,
		"resolution":"1080p",
		"aspect_ratio":"16:9",
		"image":"https://assets.example.com/first.png",
		"image_tail":"https://assets.example.com/last.png",
		"images":["https://assets.example.com/ref-1.png","https://assets.example.com/ref-2.png"],
		"video":["https://assets.example.com/ref-1.mp4","https://assets.example.com/ref-2.mp4"],
		"audio":["https://assets.example.com/ref-1.mp3","https://assets.example.com/ref-2.wav"],
		"with_audio":false,
		"generate_audio":true
	}`, string(info.BillingRequestInput.Body))
	require.Nil(t, adaptor.EstimateBilling(ctx, info), "duration is already priced by the tiered expression")
}

func TestValidateRequestAppliesDefaults(t *testing.T) {
	ctx, info := seedanceTestContext(t, `{
		"model":"seedance-2.0",
		"prompt":"test prompt"
	}`)

	adaptor := &TaskAdaptor{}
	require.Nil(t, adaptor.ValidateRequestAndSetAction(ctx, info))
	require.JSONEq(t, `{
		"model":"seedance-2.0",
		"prompt":"test prompt",
		"duration":5,
		"resolution":"720p"
	}`, string(info.BillingRequestInput.Body))
}

func TestValidateRequestRejectsBeforePaidSubmission(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "unsupported resolution",
			body: `{"model":"seedance-2.0","prompt":"test","duration":4,"resolution":"4k"}`,
		},
		{
			name: "unsupported model",
			body: `{"model":"seedance-2.0-mini","prompt":"test","duration":4,"resolution":"720p"}`,
		},
		{
			name: "duration too short",
			body: `{"model":"seedance-2.0","prompt":"test","duration":3,"resolution":"720p"}`,
		},
		{
			name: "private URL",
			body: `{"model":"seedance-2.0","prompt":"test","duration":4,"resolution":"720p","image":"https://127.0.0.1/a.png"}`,
		},
		{
			name: "too many images",
			body: `{"model":"seedance-2.0","prompt":"test","images":["https://a.example/1","https://a.example/2","https://a.example/3","https://a.example/4","https://a.example/5","https://a.example/6","https://a.example/7","https://a.example/8","https://a.example/9","https://a.example/10"]}`,
		},
		{
			name: "too many audio files",
			body: `{"model":"seedance-2.0","prompt":"test","image":"https://a.example/ref.png","audio":["https://a.example/1.mp3","https://a.example/2.mp3","https://a.example/3.mp3","https://a.example/4.mp3"]}`,
		},
		{
			name: "audio without image or video",
			body: `{"model":"seedance-2.0","prompt":"test","audio":"https://a.example/ref.mp3"}`,
		},
		{
			name: "with audio must be boolean",
			body: `{"model":"seedance-2.0","prompt":"test","with_audio":"yes"}`,
		},
		{
			name: "unsupported field",
			body: `{"model":"seedance-2.0","prompt":"test","size":"1280x720"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, info := seedanceTestContext(t, test.body)
			taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info)
			require.NotNil(t, taskErr)
			require.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
			require.True(t, taskErr.LocalError)
		})
	}
}

func TestBuildRequestUsesMappedModelAndStableIdempotencyKey(t *testing.T) {
	ctx, info := seedanceTestContext(t, `{
		"model":"seedance-2.0",
		"prompt":"test prompt",
		"duration":4,
		"resolution":"480p",
		"image_url":"https://assets.example.com/first.png",
		"audio":"https://assets.example.com/reference.mp3",
		"with_audio":true,
		"generate_audio":false
	}`)
	info.PublicTaskID = "task_local_one"
	info.UpstreamModelName = "seedance-2.0"

	adaptor := &TaskAdaptor{apiKey: "redacted-test-key", baseURL: "https://upstream.example"}
	require.Nil(t, adaptor.ValidateRequestAndSetAction(ctx, info))

	bodyReader, err := adaptor.BuildRequestBody(ctx, info)
	require.NoError(t, err)
	body, err := io.ReadAll(bodyReader)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model":"seedance-2.0",
		"prompt":"test prompt",
		"duration":4,
		"resolution":"480p",
		"image":"https://assets.example.com/first.png",
		"audio":"https://assets.example.com/reference.mp3",
		"with_audio":true,
		"generate_audio":false
	}`, string(body))

	reqOne := httptest.NewRequest(http.MethodPost, "https://upstream.example/api/v1/video-tasks", nil)
	reqTwo := httptest.NewRequest(http.MethodPost, "https://upstream.example/api/v1/video-tasks", nil)
	require.NoError(t, adaptor.BuildRequestHeader(ctx, reqOne, info))
	require.NoError(t, adaptor.BuildRequestHeader(ctx, reqTwo, info))
	require.Equal(t, reqOne.Header.Get("Idempotency-Key"), reqTwo.Header.Get("Idempotency-Key"))
	require.NotEmpty(t, reqOne.Header.Get("Idempotency-Key"))

	otherInfo := *info
	otherInfo.PublicTaskID = "task_local_two"
	reqThree := httptest.NewRequest(http.MethodPost, "https://upstream.example/api/v1/video-tasks", nil)
	require.NoError(t, adaptor.BuildRequestHeader(ctx, reqThree, &otherInfo))
	require.NotEqual(t, reqOne.Header.Get("Idempotency-Key"), reqThree.Header.Get("Idempotency-Key"))
	require.Equal(t, "application/json", reqOne.Header.Get("Content-Type"))
}

func TestDoResponseReturnsOnlyLocalTaskIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	response := &http.Response{
		StatusCode: http.StatusAccepted,
		Body: io.NopCloser(bytes.NewBufferString(`{
			"object":"video_task",
			"task_id":"videotask_private_upstream",
			"status":"queued",
			"model":"seedance-2.0",
			"resolution":"480p",
			"duration":4,
			"billing":{"estimated_cost":3.4}
		}`)),
	}
	info := &relaycommon.RelayInfo{
		OriginModelName: "seedance-2.0",
		BillingRequestInput: &billingexpr.RequestInput{
			Body: []byte(`{"model":"seedance-2.0","duration":4,"resolution":"480p"}`),
		},
		TaskRelayInfo: &relaycommon.TaskRelayInfo{
			PublicTaskID: "task_public",
		},
	}

	upstreamID, taskData, taskErr := (&TaskAdaptor{}).DoResponse(ctx, response, info)
	require.Nil(t, taskErr)
	require.Equal(t, "videotask_private_upstream", upstreamID)
	require.NotContains(t, recorder.Body.String(), "videotask_private_upstream")
	require.Contains(t, recorder.Body.String(), "task_public")
	require.NotContains(t, string(taskData), "videotask_private_upstream")
}

func TestAdjustBillingOnSubmitUsesProviderQuoteForMix(t *testing.T) {
	info := &relaycommon.RelayInfo{
		BillingRequestInput: &billingexpr.RequestInput{
			Body: []byte(`{
				"model":"seedance-2.0",
				"duration":4,
				"resolution":"720p",
				"video":["https://assets.example.com/reference.mp4"]
			}`),
		},
		PriceData: types.PriceData{ModelPrice: 3.52},
	}

	ratios := (&TaskAdaptor{}).AdjustBillingOnSubmit(info, []byte(`{
		"mix":true,
		"quoted_customer_cost":8.8
	}`))
	require.InDelta(t, 2.5, ratios["mix_quote_ratio"], 0.000001)
}

func TestQuotedCustomerCostAppliesSaleToPurchaseRatioOnlyForMix(t *testing.T) {
	mixInfo := &relaycommon.RelayInfo{
		BillingRequestInput: &billingexpr.RequestInput{
			Body: []byte(`{"model":"seedance-2.0","video":"https://assets.example.com/reference.mp4"}`),
		},
	}
	require.InDelta(t, 4.4, quotedCustomerCost(mixInfo, 4.25), 0.000001)

	plainInfo := &relaycommon.RelayInfo{
		BillingRequestInput: &billingexpr.RequestInput{
			Body: []byte(`{"model":"seedance-2.0"}`),
		},
	}
	require.Zero(t, quotedCustomerCost(plainInfo, 4.25))
}

func TestParseTaskResultMapsAllUpstreamStates(t *testing.T) {
	adaptor := &TaskAdaptor{}
	tests := []struct {
		body   string
		status model.TaskStatus
		url    string
		reason string
	}{
		{`{"status":"queued"}`, model.TaskStatusQueued, "", ""},
		{`{"status":"running"}`, model.TaskStatusInProgress, "", ""},
		{`{"status":"succeeded","result":{"video_url":"https://assets.example.com/result.mp4"}}`, model.TaskStatusSuccess, "https://assets.example.com/result.mp4", ""},
		{`{"status":"failed","error":{"message":"generation rejected"}}`, model.TaskStatusFailure, "", "generation rejected"},
	}
	for _, test := range tests {
		result, err := adaptor.ParseTaskResult([]byte(test.body))
		require.NoError(t, err)
		require.Equal(t, test.status, model.TaskStatus(result.Status))
		require.Equal(t, test.url, result.Url)
		require.Equal(t, test.reason, result.Reason)
	}
}

func TestConvertToOpenAIVideoUsesLocalContentRoute(t *testing.T) {
	oldServerAddress := system_setting.ServerAddress
	system_setting.ServerAddress = "https://multimodal.vibelearning.top"
	t.Cleanup(func() { system_setting.ServerAddress = oldServerAddress })

	body, err := (&TaskAdaptor{}).ConvertToOpenAIVideo(&model.Task{
		TaskID:   "task_public",
		Status:   model.TaskStatusSuccess,
		Progress: "100%",
		PrivateData: model.TaskPrivateData{
			ResultURL: "https://upstream.example/private-result.mp4",
		},
	})
	require.NoError(t, err)
	require.JSONEq(t, `{
		"task_id":"task_public",
		"id":"task_public",
		"status":"completed",
		"progress":100,
		"completed":true,
		"failed":false,
		"query_endpoint":"/v1/videos/task_public",
		"video_url":"https://multimodal.vibelearning.top/v1/videos/task_public/content"
	}`, string(body))
	require.NotContains(t, string(body), "upstream.example")
}
