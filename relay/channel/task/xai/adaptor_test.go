package xai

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
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestValidateRequestAndSetActionNormalizesSecondsForBilling(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{
		"model":"grok-imagine-video-1.5-preview",
		"prompt":"test",
		"image_url":"https://example.com/demo.png",
		"seconds":"5",
		"size":"1280x720"
	}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	info := &relaycommon.RelayInfo{
		RequestHeaders: map[string]string{
			"Content-Type": "application/json",
		},
		ChannelMeta:   &relaycommon.ChannelMeta{},
		TaskRelayInfo: &relaycommon.TaskRelayInfo{},
	}
	adaptor := &TaskAdaptor{}

	taskErr := adaptor.ValidateRequestAndSetAction(ctx, info)
	require.Nil(t, taskErr)
	require.NotNil(t, info.BillingRequestInput)
	require.JSONEq(t, `{
		"model":"grok-imagine-video-1.5-preview",
		"prompt":"test",
		"duration":5,
		"seconds":"5",
		"aspect_ratio":"16:9",
		"resolution":"720p"
	}`, string(info.BillingRequestInput.Body))
}

func TestValidateRequestAndSetActionForcesFixedDurationAlias(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{
		"model":"grok-video-1.5-preview-15s",
		"prompt":"test",
		"image_url":"https://example.com/demo.png",
		"seconds":"5",
		"duration":5,
		"size":"1280x720"
	}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	info := &relaycommon.RelayInfo{
		RequestHeaders: map[string]string{
			"Content-Type": "application/json",
		},
		ChannelMeta:   &relaycommon.ChannelMeta{},
		TaskRelayInfo: &relaycommon.TaskRelayInfo{},
	}
	adaptor := &TaskAdaptor{}

	taskErr := adaptor.ValidateRequestAndSetAction(ctx, info)
	require.Nil(t, taskErr)
	require.Equal(t, "grok-imagine-video-1.5-preview", info.UpstreamModelName)
	require.NotNil(t, info.BillingRequestInput)
	require.JSONEq(t, `{
		"model":"grok-video-1.5-preview-15s",
		"prompt":"test",
		"duration":15,
		"seconds":"15",
		"aspect_ratio":"16:9",
		"resolution":"720p"
	}`, string(info.BillingRequestInput.Body))
}

func TestBuildRequestBodyForcesFixedDurationAlias(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{
		"model":"grok-video-15s",
		"prompt":"test",
		"seconds":"8",
		"duration":8,
		"image":"https://example.com/demo.png"
	}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	info := &relaycommon.RelayInfo{
		OriginModelName: "grok-video-15s",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "grok-imagine-video",
		},
	}
	adaptor := &TaskAdaptor{}

	bodyReader, err := adaptor.BuildRequestBody(ctx, info)
	require.NoError(t, err)

	body, err := io.ReadAll(bodyReader)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model":"grok-imagine-video",
		"prompt":"test",
		"duration":15,
		"image":{"url":"https://example.com/demo.png"}
	}`, string(body))
	require.False(t, gjson.GetBytes(body, "seconds").Exists())
	require.Equal(t, 1, bytes.Count(body, []byte(`"duration"`)))
}

func TestBuildRequestBodyNormalizesSelfPoolCompatibilityFields(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{
		"model":"grok-imagine-video-1.5-preview",
		"prompt":"test",
		"seconds":"5",
		"image_url":"https://example.com/demo.png",
		"size":"1280x720"
	}`))
	ctx.Request.Header.Set("Content-Type", "application/json")

	info := &relaycommon.RelayInfo{
		OriginModelName: "grok-imagine-video-1.5-preview",
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "grok-imagine-video-1.5-preview",
		},
	}
	bodyReader, err := (&TaskAdaptor{}).BuildRequestBody(ctx, info)
	require.NoError(t, err)
	body, err := io.ReadAll(bodyReader)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model":"grok-imagine-video-1.5-preview",
		"prompt":"test",
		"duration":5,
		"image":{"url":"https://example.com/demo.png"},
		"aspect_ratio":"16:9",
		"resolution":"720p"
	}`, string(body))
	require.False(t, gjson.GetBytes(body, "seconds").Exists())
	require.False(t, gjson.GetBytes(body, "image_url").Exists())
	require.False(t, gjson.GetBytes(body, "size").Exists())
}

func TestValidateRequestRejectsUnsupportedSizeLocally(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/videos", bytes.NewBufferString(`{
		"model":"grok-video-1.5-preview-10s",
		"prompt":"test",
		"image_url":"https://example.com/demo.png",
		"size":"1080x720"
	}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	info := &relaycommon.RelayInfo{
		RequestHeaders: map[string]string{"Content-Type": "application/json"},
		ChannelMeta:    &relaycommon.ChannelMeta{},
		TaskRelayInfo:  &relaycommon.TaskRelayInfo{},
	}

	taskErr := (&TaskAdaptor{}).ValidateRequestAndSetAction(ctx, info)
	require.NotNil(t, taskErr)
	require.Equal(t, http.StatusBadRequest, taskErr.StatusCode)
	require.True(t, taskErr.LocalError)
	require.ErrorContains(t, taskErr.Error, "unsupported xai video size: 1080x720")
}

func TestBuildRequestURLUsesCurrentXAIGenerationEndpoint(t *testing.T) {
	adaptor := &TaskAdaptor{baseURL: "https://example.com"}
	requestURL, err := adaptor.BuildRequestURL(&relaycommon.RelayInfo{})
	require.NoError(t, err)
	require.Equal(t, "https://example.com/v1/videos/generations", requestURL)
}

func TestDoResponseAcceptsXAIRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	response := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(bytes.NewBufferString(`{"request_id":"upstream-request"}`)),
	}
	info := &relaycommon.RelayInfo{
		OriginModelName:     "grok-video-10s",
		TaskRelayInfo:       &relaycommon.TaskRelayInfo{PublicTaskID: "task_public"},
		BillingRequestInput: &billingexpr.RequestInput{Body: []byte(`{"duration":10}`)},
	}

	upstreamID, _, taskErr := (&TaskAdaptor{}).DoResponse(ctx, response, info)
	require.Nil(t, taskErr)
	require.Equal(t, "upstream-request", upstreamID)
	require.JSONEq(t, `{
		"id":"task_public",
		"task_id":"task_public",
		"object":"",
		"model":"grok-video-10s",
		"status":"queued",
		"progress":0,
		"seconds":"10",
		"query_endpoint":"/v1/videos/task_public"
	}`, recorder.Body.String())
}

func TestParseTaskResultUsesNestedVideoURL(t *testing.T) {
	adaptor := &TaskAdaptor{}

	taskInfo, err := adaptor.ParseTaskResult([]byte(`{
		"id":"task_xxx",
		"status":"completed",
		"progress":100,
		"video":{"url":"https://example.com/result.mp4"}
	}`))
	require.NoError(t, err)
	require.Equal(t, "SUCCESS", string(taskInfo.Status))
	require.Equal(t, "https://example.com/result.mp4", taskInfo.Url)
}

func TestParseTaskResultUsesCurrentXAIStatuses(t *testing.T) {
	adaptor := &TaskAdaptor{}

	taskInfo, err := adaptor.ParseTaskResult([]byte(`{
		"status":"done",
		"progress":100,
		"video":{"url":"https://example.com/result.mp4"}
	}`))
	require.NoError(t, err)
	require.Equal(t, "SUCCESS", string(taskInfo.Status))

	taskInfo, err = adaptor.ParseTaskResult([]byte(`{"status":"expired"}`))
	require.NoError(t, err)
	require.Equal(t, "FAILURE", string(taskInfo.Status))
}

func TestConvertToOpenAIVideoUsesLocalProxyURL(t *testing.T) {
	system_setting.ServerAddress = "https://multimodal.vibelearning.top"
	adaptor := &TaskAdaptor{}

	body, err := adaptor.ConvertToOpenAIVideo(&model.Task{
		TaskID:     "task_demo",
		Status:     model.TaskStatusSuccess,
		Progress:   "100%",
		FailReason: "https://upstream.example/video.mp4",
	})
	require.NoError(t, err)
	require.JSONEq(t, `{
		"task_id":"task_demo",
		"id":"task_demo",
		"status":"completed",
		"progress":100,
		"video_url":"https://multimodal.vibelearning.top/v1/videos/task_demo/content",
		"completed":true,
		"failed":false,
		"query_endpoint":"/v1/videos/task_demo"
	}`, string(body))
}
