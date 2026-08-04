package wxart

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func wxartTestContext(t *testing.T, body string) (*gin.Context, *relaycommon.RelayInfo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	return ctx, &relaycommon.RelayInfo{
		RequestHeaders: map[string]string{"Content-Type": "application/json"},
		ChannelMeta:    &relaycommon.ChannelMeta{},
		TaskRelayInfo:  &relaycommon.TaskRelayInfo{},
	}
}

func TestValidateRequestDefaultsAndNormalizesPerRequestAlias(t *testing.T) {
	ctx, info := wxartTestContext(t, `{
		"model":"grok-imagine-video-1.5-preview-t",
		"prompt":" test prompt ",
		"size":"1280x720",
		"image_url":"https://example.com/frame.png",
		"duration":10
	}`)

	require.Nil(t, (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info))
	require.JSONEq(t, `{
		"model":"grok-imagine-video-1.5-preview-t",
		"prompt":"test prompt",
		"resolution":"720p",
		"request_mode":"default",
		"images_url":["https://example.com/frame.png"],
		"duration":10
	}`, string(info.BillingRequestInput.Body))
}

func TestValidateRequestRequiresExactlyOneImageForGrokImagine15(t *testing.T) {
	tests := []string{
		`{"model":"grok-imagine-video-1.5-preview-t","prompt":"hello","resolution":"720p"}`,
		`{"model":"grok-imagine-video-1.5-preview-t","prompt":"hello","resolution":"720p","images_url":[]}`,
		`{"model":"grok-imagine-video-1.5-preview-t","prompt":"hello","resolution":"720p","images_url":["https://example.com/a.png","https://example.com/b.png"]}`,
	}
	for _, body := range tests {
		ctx, info := wxartTestContext(t, body)
		taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info)
		require.NotNil(t, taskErr)
		require.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
		require.ErrorContains(t, taskErr.Error, "requires exactly one images_url")
	}
}

func TestValidateRequestRejectsUnsupportedTiersAndModesLocally(t *testing.T) {
	tests := []string{
		`{"model":"grok-imagine-video-1.5-preview","prompt":"test"}`,
		`{"model":"grok-video-3-t","prompt":"test","resolution":"1080p"}`,
		`{"model":"veo3.1-fast-t","prompt":"test","request_mode":"edit"}`,
		`{"model":"omni-flash-t","prompt":"test","request_mode":"unknown"}`,
	}
	for _, body := range tests {
		ctx, info := wxartTestContext(t, body)
		taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info)
		require.NotNil(t, taskErr)
		require.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
		require.True(t, taskErr.LocalError)
	}
}

func TestValidateRequestAcceptsVeo31HighResolutionTiers(t *testing.T) {
	for _, resolution := range []string{"1080p", "4k"} {
		body := fmt.Sprintf(`{"model":"veo3.1-t","prompt":"test","resolution":%q,"duration":8}`, resolution)
		ctx, info := wxartTestContext(t, body)
		require.Nil(t, (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info))
		require.JSONEq(t, body[:len(body)-1]+`,"request_mode":"default"}`, string(info.BillingRequestInput.Body))
	}
}

func TestBuildRequestUsesMappedUpstreamModelAndStableIdempotency(t *testing.T) {
	ctx, info := wxartTestContext(t, `{"model":"omni-flash-t","prompt":"test","resolution":"4k","request_mode":"edit"}`)
	info.PublicTaskID = "task_public_one"
	info.UpstreamModelName = "omni-flash"
	adaptor := &TaskAdaptor{apiKey: "redacted-test-key", baseURL: "https://upstream.example"}
	require.Nil(t, adaptor.ValidateRequestAndSetAction(ctx, info))

	reader, err := adaptor.BuildRequestBody(ctx, info)
	require.NoError(t, err)
	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.JSONEq(t, `{"model":"omni-flash","prompt":"test","resolution":"4k","request_mode":"edit"}`, string(body))

	one := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/videos", nil)
	two := httptest.NewRequest(http.MethodPost, "https://upstream.example/v1/videos", nil)
	require.NoError(t, adaptor.BuildRequestHeader(ctx, one, info))
	require.NoError(t, adaptor.BuildRequestHeader(ctx, two, info))
	require.NotEmpty(t, one.Header.Get("Idempotency-Key"))
	require.Equal(t, one.Header.Get("Idempotency-Key"), two.Header.Get("Idempotency-Key"))
	require.Equal(t, "Bearer redacted-test-key", one.Header.Get("Authorization"))
}

func TestDoResponseRedactsUpstreamIdentity(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	resp := &http.Response{StatusCode: http.StatusAccepted, Body: io.NopCloser(bytes.NewBufferString(`{
		"task_id":"private-upstream-task",
		"status":"queued",
		"video_url":"https://private.example/result.mp4"
	}`))}
	info := &relaycommon.RelayInfo{
		OriginModelName: "grok-video-3-t",
		TaskRelayInfo:   &relaycommon.TaskRelayInfo{PublicTaskID: "task_public"},
	}

	upstreamID, taskData, taskErr := (&TaskAdaptor{}).DoResponse(ctx, resp, info)
	require.Nil(t, taskErr)
	require.Equal(t, "private-upstream-task", upstreamID)
	require.NotContains(t, recorder.Body.String(), "private-upstream-task")
	require.NotContains(t, recorder.Body.String(), "private.example")
	require.NotContains(t, string(taskData), "private-upstream-task")
	require.NotContains(t, string(taskData), "private.example")
	require.Contains(t, recorder.Body.String(), "task_public")
}

func TestFetchTaskUsesPollingAuthorization(t *testing.T) {
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		authorization = req.Header.Get("Authorization")
		require.Equal(t, "/v1/videos/private-task", req.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"queued"}`))
	}))
	defer server.Close()

	resp, err := (&TaskAdaptor{}).FetchTask(server.URL, "redacted-poll-key", map[string]any{"task_id": "private-task"}, "")
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, "Bearer redacted-poll-key", authorization)
}

func TestParseTaskResultMapsProviderStates(t *testing.T) {
	tests := []struct {
		body   string
		status model.TaskStatus
		url    string
		reason string
	}{
		{`{"status":"queued"}`, model.TaskStatusQueued, "", ""},
		{`{"task":{"status":"running","progress":42}}`, model.TaskStatusInProgress, "", ""},
		{`{"status":"succeeded","result":{"video_url":"https://assets.example/result.mp4"}}`, model.TaskStatusSuccess, "https://assets.example/result.mp4", ""},
		{`{"status":"failed","error":{"message":"generation rejected"}}`, model.TaskStatusFailure, "", "generation rejected"},
	}
	for _, test := range tests {
		result, err := (&TaskAdaptor{}).ParseTaskResult([]byte(test.body))
		require.NoError(t, err)
		require.Equal(t, test.status, model.TaskStatus(result.Status))
		require.Equal(t, test.url, result.Url)
		require.Equal(t, test.reason, result.Reason)
	}
}

func TestPerRequestPricingMatrixWithWxartGroupRatio(t *testing.T) {
	tests := []struct {
		model      string
		body       string
		finalPrice float64
	}{
		{"grok-imagine-video-1.5-preview-t", `{"resolution":"480p"}`, 0.75},
		{"grok-video-3-t", `{"resolution":"720p"}`, 0.60},
		{"omni-flash-t", `{"resolution":"720p","request_mode":"default"}`, 1.125},
		{"omni-flash-t", `{"resolution":"1080p","request_mode":"default"}`, 1.425},
		{"omni-flash-t", `{"resolution":"4k","request_mode":"default"}`, 4.05},
		{"omni-flash-t", `{"resolution":"720p","request_mode":"edit"}`, 1.575},
		{"omni-flash-t", `{"resolution":"1080p","request_mode":"edit"}`, 1.875},
		{"omni-flash-t", `{"resolution":"4k","request_mode":"edit"}`, 4.20},
		{"veo3.1-t", `{"resolution":"720p"}`, 8.25},
		{"veo3.1-t", `{"resolution":"1080p"}`, 10.50},
		{"veo3.1-t", `{"resolution":"4k"}`, 13.50},
		{"veo3.1-fast-t", `{"resolution":"720p"}`, 0.825},
		{"veo3.1-fast-t", `{"resolution":"1080p"}`, 1.125},
		{"veo3.1-fast-t", `{"resolution":"4k"}`, 3.15},
		{"veo3.1-pre-t", `{"resolution":"720p"}`, 0.675},
		{"veo3.1-pre-t", `{"resolution":"1080p"}`, 0.825},
		{"veo3.1-pre-t", `{"resolution":"4k"}`, 3.15},
	}
	for _, test := range tests {
		expr, ok := billing_setting.GetBillingExpr(test.model)
		require.True(t, ok, test.model)
		base, _, err := billingexpr.RunExprWithRequest(expr, billingexpr.TokenParams{}, billingexpr.RequestInput{Body: []byte(test.body)})
		require.NoError(t, err, test.model)
		require.InDelta(t, test.finalPrice, base*1.5, 0.000001, test.model)
	}
}
