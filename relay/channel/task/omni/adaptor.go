package omni

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel"
	taskcommon "github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type submitTask struct {
	ID            string `json:"id"`
	TaskID        string `json:"task_id"`
	Object        string `json:"object"`
	Model         string `json:"model"`
	Status        string `json:"status"`
	Progress      int    `json:"progress"`
	VideoURL      string `json:"video_url"`
	QueryEndpoint string `json:"query_endpoint"`
	Task          struct {
		TaskID        string `json:"task_id"`
		ID            string `json:"id"`
		Status        string `json:"status"`
		Progress      int    `json:"progress"`
		VideoURL      string `json:"video_url"`
		QueryEndpoint string `json:"query_endpoint"`
	} `json:"task"`
}

type queryTask struct {
	TaskID         string `json:"task_id"`
	ID             string `json:"id"`
	Status         string `json:"status"`
	Progress       int    `json:"progress"`
	VideoURL       string `json:"video_url"`
	Completed      bool   `json:"completed"`
	Failed         bool   `json:"failed"`
	UpstreamTaskID string `json:"upstream_task_id"`
	QueryEndpoint  string `json:"query_endpoint"`
	Raw            struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error,omitempty"`
	} `json:"raw,omitempty"`
}

type TaskAdaptor struct {
	taskcommon.BaseBilling
	apiKey        string
	baseURL       string
	taskQueryBase string
}

func buildOmniDebugPayload(originalBody []byte, forwardedBody []byte) json.RawMessage {
	debugPayload := map[string]any{
		"request": map[string]any{},
	}

	if gjson.GetBytes(originalBody, "video").Exists() {
		debugPayload["request"].(map[string]any)["input_video"] = gjson.GetBytes(originalBody, "video").Value()
	}
	if gjson.GetBytes(originalBody, "image_url").Exists() {
		debugPayload["request"].(map[string]any)["input_image_url"] = gjson.GetBytes(originalBody, "image_url").Value()
	}
	if gjson.GetBytes(originalBody, "image").Exists() {
		debugPayload["request"].(map[string]any)["input_image_alias"] = gjson.GetBytes(originalBody, "image").Value()
	}
	if gjson.GetBytes(originalBody, "images").Exists() {
		debugPayload["request"].(map[string]any)["input_images_alias"] = gjson.GetBytes(originalBody, "images").Value()
	}

	forwarded := map[string]any{}
	if gjson.GetBytes(forwardedBody, "video").Exists() {
		forwarded["video"] = gjson.GetBytes(forwardedBody, "video").Value()
	}
	if gjson.GetBytes(forwardedBody, "image_url").Exists() {
		forwarded["image_url"] = gjson.GetBytes(forwardedBody, "image_url").Value()
	}
	if gjson.GetBytes(forwardedBody, "model").Exists() {
		forwarded["model"] = gjson.GetBytes(forwardedBody, "model").Value()
	}
	if gjson.GetBytes(forwardedBody, "duration").Exists() {
		forwarded["duration"] = gjson.GetBytes(forwardedBody, "duration").Value()
	}
	if gjson.GetBytes(forwardedBody, "size").Exists() {
		forwarded["size"] = gjson.GetBytes(forwardedBody, "size").Value()
	}
	if gjson.GetBytes(forwardedBody, "aspect_ratio").Exists() {
		forwarded["aspect_ratio"] = gjson.GetBytes(forwardedBody, "aspect_ratio").Value()
	}
	if len(forwarded) > 0 {
		debugPayload["forwarded"] = forwarded
	}

	b, err := common.Marshal(debugPayload)
	if err != nil {
		return nil
	}
	return json.RawMessage(b)
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	a.apiKey = info.ApiKey
	a.baseURL = strings.TrimRight(info.ChannelBaseUrl, "/")
	a.taskQueryBase = strings.TrimRight(info.ChannelOtherSettings.TaskQueryBaseURL, "/")
	if a.taskQueryBase == "" {
		a.taskQueryBase = DefaultTaskQueryBase
	}
}

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	taskErr := relaycommon.ValidateBasicTaskRequest(c, info, constant.TaskActionGenerate)
	if taskErr != nil {
		return taskErr
	}

	req, err := relaycommon.GetTaskRequest(c)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	if strings.TrimSpace(req.Model) == "" {
		return service.TaskErrorWrapperLocal(fmt.Errorf("model field is required"), "missing_model", http.StatusBadRequest)
	}
	if !strings.HasPrefix(strings.ToLower(req.Model), "omni_flash-") {
		return service.TaskErrorWrapperLocal(fmt.Errorf("unsupported omni model: %s", req.Model), "invalid_model", http.StatusBadRequest)
	}
	return nil
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	return fmt.Sprintf("%s/v1/videos", a.baseURL), nil
}

func (a *TaskAdaptor) BuildRequestHeader(c *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/json")
	return nil
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, errors.Wrap(err, "get_request_body_failed")
	}
	cachedBody, err := storage.Bytes()
	if err != nil {
		return nil, errors.Wrap(err, "read_body_bytes_failed")
	}

	body := cachedBody
	if body, err = sjson.SetBytes(body, "model", info.UpstreamModelName); err != nil {
		return nil, errors.Wrap(err, "set_model_failed")
	}

	// Accept our internal `image` / `images[0]` aliases while preserving the
	// documented upstream shape that uses `image_url`.
	if !gjson.GetBytes(body, "image_url").Exists() {
		if image := gjson.GetBytes(body, "image"); image.Exists() && strings.TrimSpace(image.String()) != "" {
			body, err = sjson.SetBytes(body, "image_url", image.String())
			if err != nil {
				return nil, errors.Wrap(err, "set_image_url_failed")
			}
		} else if images := gjson.GetBytes(body, "images.0"); images.Exists() && strings.TrimSpace(images.String()) != "" {
			body, err = sjson.SetBytes(body, "image_url", images.String())
			if err != nil {
				return nil, errors.Wrap(err, "set_image_url_failed")
			}
		}
	}

	if debugPayload := buildOmniDebugPayload(cachedBody, body); len(debugPayload) > 0 {
		common.SetContextKey(c, "omni_debug_payload", debugPayload)
	}

	return bytes.NewReader(body), nil
}

func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (taskID string, taskData []byte, taskErr *dto.TaskError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
	}
	_ = resp.Body.Close()

	var submitResp submitTask
	if err := common.Unmarshal(responseBody, &submitResp); err != nil {
		return "", nil, service.TaskErrorWrapper(errors.Wrapf(err, "body: %s", responseBody), "unmarshal_response_body_failed", http.StatusInternalServerError)
	}

	upstreamID := submitResp.Task.TaskID
	if upstreamID == "" {
		upstreamID = submitResp.Task.ID
	}
	if upstreamID == "" {
		upstreamID = submitResp.ID
	}
	if upstreamID == "" {
		return "", nil, service.TaskErrorWrapper(fmt.Errorf("task_id is empty"), "invalid_response", http.StatusInternalServerError)
	}

	if submitResp.Task.TaskID == "" && submitResp.Task.ID == "" {
		submitResp.Task.TaskID = submitResp.TaskID
		submitResp.Task.ID = submitResp.ID
		submitResp.Task.Status = submitResp.Status
		submitResp.Task.Progress = submitResp.Progress
		submitResp.Task.VideoURL = submitResp.VideoURL
		submitResp.Task.QueryEndpoint = submitResp.QueryEndpoint
	}

	submitResp.ID = info.PublicTaskID
	submitResp.TaskID = info.PublicTaskID
	submitResp.Model = info.OriginModelName
	if submitResp.Status == "" {
		submitResp.Status = submitResp.Task.Status
	}
	if submitResp.Progress == 0 {
		submitResp.Progress = submitResp.Task.Progress
	}
	if submitResp.VideoURL == "" {
		submitResp.VideoURL = submitResp.Task.VideoURL
	}
	submitResp.QueryEndpoint = fmt.Sprintf("/v1/videos/%s", info.PublicTaskID)
	submitResp.Task.TaskID = info.PublicTaskID
	submitResp.Task.ID = info.PublicTaskID
	submitResp.Task.QueryEndpoint = fmt.Sprintf("/v1/videos/%s", info.PublicTaskID)

	publicBody, err := common.Marshal(submitResp)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "marshal_response_failed", http.StatusInternalServerError)
	}

	if debugValue, exists := common.GetContextKey(c, "omni_debug_payload"); exists {
		if debugPayload, ok := debugValue.(json.RawMessage); ok && len(debugPayload) > 0 {
			if taskDataWithDebug, err := sjson.SetRawBytes(responseBody, "debug.omni", []byte(debugPayload)); err == nil {
				responseBody = taskDataWithDebug
			}
		}
	}
	c.Data(http.StatusOK, "application/json", publicBody)
	return upstreamID, responseBody, nil
}

func (a *TaskAdaptor) GetModelList() []string {
	return ModelList
}

func (a *TaskAdaptor) GetChannelName() string {
	return ChannelName
}

func (a *TaskAdaptor) FetchTask(baseUrl, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || strings.TrimSpace(taskID) == "" {
		return nil, fmt.Errorf("invalid task_id")
	}

	uri := fmt.Sprintf("%s/v1/videos/%s", a.taskQueryBase, taskID)
	req, err := http.NewRequest(http.MethodGet, uri, nil)
	if err != nil {
		return nil, err
	}

	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	return client.Do(req)
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	resTask := queryTask{}
	if err := common.Unmarshal(respBody, &resTask); err != nil {
		return nil, errors.Wrap(err, "unmarshal task result failed")
	}

	taskInfo := &relaycommon.TaskInfo{Code: 0}
	switch resTask.Status {
	case "queued", "pending":
		taskInfo.Status = model.TaskStatusQueued
	case "submitted":
		taskInfo.Status = model.TaskStatusSubmitted
	case "processing", "in_progress":
		taskInfo.Status = model.TaskStatusInProgress
	case "completed":
		taskInfo.Status = model.TaskStatusSuccess
		taskInfo.Url = strings.TrimSpace(resTask.VideoURL)
	case "failed", "cancelled":
		taskInfo.Status = model.TaskStatusFailure
		if resTask.Raw.Error != nil && strings.TrimSpace(resTask.Raw.Error.Message) != "" {
			taskInfo.Reason = resTask.Raw.Error.Message
		} else {
			taskInfo.Reason = "task failed"
		}
	default:
		if resTask.Completed {
			taskInfo.Status = model.TaskStatusSuccess
			taskInfo.Url = strings.TrimSpace(resTask.VideoURL)
		} else if resTask.Failed {
			taskInfo.Status = model.TaskStatusFailure
			if resTask.Raw.Error != nil && strings.TrimSpace(resTask.Raw.Error.Message) != "" {
				taskInfo.Reason = resTask.Raw.Error.Message
			} else {
				taskInfo.Reason = "task failed"
			}
		}
	}

	if resTask.Progress > 0 && resTask.Progress < 100 {
		taskInfo.Progress = fmt.Sprintf("%d%%", resTask.Progress)
	}
	return taskInfo, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	progress := 0
	if trimmed := strings.TrimSuffix(strings.TrimSpace(task.Progress), "%"); trimmed != "" {
		progress, _ = strconv.Atoi(trimmed)
	}

	status := "processing"
	completed := false
	failed := false
	switch task.Status {
	case model.TaskStatusQueued, model.TaskStatusSubmitted:
		status = "queued"
	case model.TaskStatusInProgress:
		status = "processing"
	case model.TaskStatusSuccess:
		status = "completed"
		completed = true
		if progress == 0 {
			progress = 100
		}
	case model.TaskStatusFailure:
		status = "failed"
		failed = true
		if progress == 0 {
			progress = 100
		}
	}

	resp := map[string]any{
		"task_id":        task.TaskID,
		"id":             task.TaskID,
		"status":         status,
		"progress":       progress,
		"completed":      completed,
		"failed":         failed,
		"query_endpoint": fmt.Sprintf("/v1/videos/%s", task.TaskID),
	}
	if completed {
		resp["video_url"] = taskcommon.BuildProxyURL(task.TaskID)
	} else {
		resp["video_url"] = ""
	}
	if failed && strings.TrimSpace(task.FailReason) != "" {
		resp["raw"] = map[string]any{
			"error": map[string]any{
				"code":    "upstream_error",
				"message": task.FailReason,
			},
		}
	}
	return common.Marshal(resp)
}
