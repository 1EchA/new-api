package xai

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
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
		"size":"1280x720"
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
	}
	adaptor := &TaskAdaptor{}

	taskErr := adaptor.ValidateRequestAndSetAction(ctx, info)
	require.Nil(t, taskErr)
	require.Equal(t, "grok-imagine-video-1.5-preview", info.UpstreamModelName)
	require.NotNil(t, info.BillingRequestInput)
	require.JSONEq(t, `{
		"model":"grok-video-1.5-preview-15s",
		"prompt":"test",
		"image_url":"https://example.com/demo.png",
		"duration":15,
		"seconds":"15",
		"size":"1280x720"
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
		OriginModelName:   "grok-video-15s",
		UpstreamModelName: "grok-imagine-video",
	}
	adaptor := &TaskAdaptor{}

	bodyReader, err := adaptor.BuildRequestBody(ctx, info)
	require.NoError(t, err)

	body, err := io.ReadAll(bodyReader)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"model":"grok-imagine-video",
		"prompt":"test",
		"seconds":"15",
		"duration":15,
		"image":"https://example.com/demo.png",
		"image_url":"https://example.com/demo.png"
	}`, string(body))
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
