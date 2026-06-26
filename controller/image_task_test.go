package controller

import (
	"encoding/json"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/require"
)

func TestNewImageTaskStatusResponseKeepsUsage(t *testing.T) {
	task := &model.Task{
		TaskID:     "task_demo",
		Platform:   imageTaskPlatform,
		Action:     imageTaskActionGenerate,
		Status:     model.TaskStatusSuccess,
		CreatedAt:  1781803308,
		FinishTime: 1781803330,
		Progress:   "100%",
		Data: []byte(`{
			"created": 1781803308,
			"data": [{"url": "https://example.com/image.png"}],
			"usage": {"prompt_tokens": 19, "completion_tokens": 734, "total_tokens": 753}
		}`),
	}

	resp := newImageTaskStatusResponse(task)

	require.Equal(t, "completed", resp.Status)
	require.NotNil(t, resp.Response)
	require.NotNil(t, resp.Response.Usage)
	require.Equal(t, 19, resp.Response.Usage.PromptTokens)
	require.Equal(t, 734, resp.Response.Usage.CompletionTokens)
	require.Equal(t, 753, resp.Response.Usage.TotalTokens)
	require.Equal(t, "/v1/images/generations/tasks/task_demo", resp.QueryEndpoint)
}

func TestOpenAIErrorFromTaskMasksFailure(t *testing.T) {
	body, err := json.Marshal(openAIErrorEnvelope{
		Error: types.OpenAIError{
			Message: "upstream failed at https://api.example.com/v1/images?key=secret",
			Type:    string(types.ErrorTypeNewAPIError),
			Code:    types.ErrorCodeBadResponse,
		},
	})
	require.NoError(t, err)

	task := &model.Task{
		TaskID: "task_failed",
		Status: model.TaskStatusFailure,
		Data:   body,
	}

	openAIError := openAIErrorFromTask(task)
	require.NotContains(t, openAIError.Message, "api.example.com")
	require.NotContains(t, openAIError.Message, "key=secret")
	require.Contains(t, openAIError.Message, "https://***.com")
}
