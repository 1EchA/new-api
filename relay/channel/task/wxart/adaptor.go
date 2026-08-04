package wxart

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
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/relay/channel"
	taskcommon "github.com/QuantumNous/new-api/relay/channel/task/taskcommon"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const normalizedRequestContextKey = "wxart_normalized_request"

var idempotencyNamespace = uuid.MustParse("a4154f2c-bc23-4b78-a60b-a41d01b0e34a")

type normalizedRequest struct {
	Body        map[string]any
	Model       string
	Prompt      string
	Resolution  string
	RequestMode string
}

type submitTask struct {
	ID     string `json:"id"`
	TaskID string `json:"task_id"`
	Status string `json:"status"`
	Task   struct {
		ID     string `json:"id"`
		TaskID string `json:"task_id"`
		Status string `json:"status"`
	} `json:"task"`
}

type queryTask struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	Status    string `json:"status"`
	Progress  int    `json:"progress"`
	VideoURL  string `json:"video_url"`
	Completed bool   `json:"completed"`
	Failed    bool   `json:"failed"`
	Result    struct {
		VideoURL string `json:"video_url"`
		URL      string `json:"url"`
	} `json:"result"`
	Task struct {
		Status   string `json:"status"`
		Progress int    `json:"progress"`
		VideoURL string `json:"video_url"`
		Result   struct {
			VideoURL string `json:"video_url"`
			URL      string `json:"url"`
		} `json:"result"`
	} `json:"task"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type TaskAdaptor struct {
	taskcommon.BaseBilling
	apiKey  string
	baseURL string
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	a.apiKey = info.ApiKey
	a.baseURL = strings.TrimRight(info.ChannelBaseUrl, "/")
}

func (a *TaskAdaptor) ValidateRequestAndSetAction(c *gin.Context, info *relaycommon.RelayInfo) *dto.TaskError {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	body, err := storage.Bytes()
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	req, err := normalizeRequest(body)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}

	info.Action = constant.TaskActionGenerate
	c.Set("task_request", relaycommon.TaskSubmitReq{
		Model:  req.Model,
		Prompt: req.Prompt,
		Metadata: map[string]any{
			"resolution":   req.Resolution,
			"request_mode": req.RequestMode,
		},
	})
	c.Set(normalizedRequestContextKey, req)

	billingBody, err := common.Marshal(req.Body)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	info.BillingRequestInput = &billingexpr.RequestInput{Headers: info.RequestHeaders, Body: billingBody}
	return nil
}

func normalizeRequest(body []byte) (normalizedRequest, error) {
	var raw map[string]any
	if err := common.Unmarshal(body, &raw); err != nil {
		return normalizedRequest{}, fmt.Errorf("request body must be valid JSON")
	}

	modelName, ok := raw["model"].(string)
	if !ok || strings.TrimSpace(modelName) == "" {
		return normalizedRequest{}, fmt.Errorf("model is required")
	}
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	if _, ok := supportedResolutions[modelName]; !ok {
		return normalizedRequest{}, fmt.Errorf("unsupported wxart model: %s", modelName)
	}

	prompt, ok := raw["prompt"].(string)
	if !ok || strings.TrimSpace(prompt) == "" {
		return normalizedRequest{}, fmt.Errorf("prompt is required")
	}
	prompt = strings.TrimSpace(prompt)

	resolution, err := resolveResolution(raw)
	if err != nil {
		return normalizedRequest{}, err
	}
	if !supportedResolutions[modelName][resolution] {
		return normalizedRequest{}, fmt.Errorf("resolution %s is not supported by model %s", resolution, modelName)
	}

	requestMode := "default"
	if value, exists := raw["request_mode"]; exists {
		mode, ok := value.(string)
		if !ok {
			return normalizedRequest{}, fmt.Errorf("request_mode must be a string")
		}
		requestMode = strings.ToLower(strings.TrimSpace(mode))
		if requestMode == "" {
			requestMode = "default"
		}
	}
	if requestMode != "default" && requestMode != "edit" {
		return normalizedRequest{}, fmt.Errorf("unsupported request_mode: %s", requestMode)
	}
	if modelName != "omni-flash-t" && requestMode != "default" {
		return normalizedRequest{}, fmt.Errorf("request_mode edit is only supported by omni-flash-t")
	}
	if modelName == "grok-imagine-video-1.5-preview-t" {
		imageURLs, err := normalizeSingleImageURL(raw)
		if err != nil {
			return normalizedRequest{}, err
		}
		raw["images_url"] = imageURLs
		delete(raw, "image_url")
	}

	raw["model"] = modelName
	raw["prompt"] = prompt
	raw["resolution"] = resolution
	raw["request_mode"] = requestMode
	delete(raw, "size")

	return normalizedRequest{Body: raw, Model: modelName, Prompt: prompt, Resolution: resolution, RequestMode: requestMode}, nil
}

func normalizeSingleImageURL(raw map[string]any) ([]string, error) {
	value, exists := raw["images_url"]
	if !exists {
		if single, ok := raw["image_url"].(string); ok && strings.TrimSpace(single) != "" {
			return []string{strings.TrimSpace(single)}, nil
		}
		return nil, fmt.Errorf("grok-imagine-video-1.5-preview-t requires exactly one images_url")
	}

	items, ok := value.([]any)
	if !ok || len(items) != 1 {
		return nil, fmt.Errorf("grok-imagine-video-1.5-preview-t requires exactly one images_url")
	}
	imageURL, ok := items[0].(string)
	if !ok || strings.TrimSpace(imageURL) == "" {
		return nil, fmt.Errorf("grok-imagine-video-1.5-preview-t requires exactly one images_url")
	}
	return []string{strings.TrimSpace(imageURL)}, nil
}

func resolveResolution(raw map[string]any) (string, error) {
	value := raw["resolution"]
	if value == nil {
		value = raw["size"]
	}
	if value == nil {
		return "720p", nil
	}
	resolution, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("resolution must be a string")
	}
	resolution = strings.ToLower(strings.TrimSpace(resolution))
	aliases := map[string]string{
		"854x480": "480p", "480x854": "480p",
		"1280x720": "720p", "720x1280": "720p",
		"1920x1080": "1080p", "1080x1920": "1080p",
		"3840x2160": "4k", "2160x3840": "4k", "2160p": "4k",
	}
	if normalized, exists := aliases[resolution]; exists {
		resolution = normalized
	}
	if resolution != "480p" && resolution != "720p" && resolution != "1080p" && resolution != "4k" {
		return "", fmt.Errorf("unsupported resolution: %s", resolution)
	}
	return resolution, nil
}

func (a *TaskAdaptor) BuildRequestURL(_ *relaycommon.RelayInfo) (string, error) {
	return fmt.Sprintf("%s/v1/videos", a.baseURL), nil
}

func (a *TaskAdaptor) BuildRequestHeader(_ *gin.Context, req *http.Request, info *relaycommon.RelayInfo) error {
	if info == nil || info.TaskRelayInfo == nil || strings.TrimSpace(info.PublicTaskID) == "" {
		return fmt.Errorf("public task ID is required for idempotent submission")
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", stableIdempotencyKey(info.PublicTaskID))
	return nil
}

func stableIdempotencyKey(publicTaskID string) string {
	return uuid.NewSHA1(idempotencyNamespace, []byte(strings.TrimSpace(publicTaskID))).String()
}

func (a *TaskAdaptor) BuildRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	value, ok := c.Get(normalizedRequestContextKey)
	if !ok {
		return nil, fmt.Errorf("normalized request not found")
	}
	req, ok := value.(normalizedRequest)
	if !ok {
		return nil, fmt.Errorf("invalid normalized request")
	}
	req.Body["model"] = info.UpstreamModelName
	body, err := common.Marshal(req.Body)
	if err != nil {
		return nil, fmt.Errorf("marshal request failed: %w", err)
	}
	return bytes.NewReader(body), nil
}

func (a *TaskAdaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (*http.Response, error) {
	return channel.DoTaskApiRequest(a, c, info, requestBody)
}

func (a *TaskAdaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (string, []byte, *dto.TaskError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
	}
	_ = resp.Body.Close()

	var upstream submitTask
	if err := common.Unmarshal(responseBody, &upstream); err != nil {
		return "", nil, service.TaskErrorWrapper(err, "unmarshal_response_body_failed", http.StatusInternalServerError)
	}
	upstreamID := firstNonEmpty(upstream.TaskID, upstream.ID, upstream.Task.TaskID, upstream.Task.ID)
	if upstreamID == "" {
		return "", nil, service.TaskErrorWrapper(fmt.Errorf("task_id is empty"), "invalid_response", http.StatusInternalServerError)
	}
	status := firstNonEmpty(upstream.Status, upstream.Task.Status, "queued")
	publicBody, err := common.Marshal(map[string]any{
		"object": "video_task", "id": info.PublicTaskID, "task_id": info.PublicTaskID,
		"status": normalizePublicStatus(status), "progress": 10, "model": info.OriginModelName,
		"query_endpoint": fmt.Sprintf("/v1/videos/%s", info.PublicTaskID),
	})
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "marshal_response_failed", http.StatusInternalServerError)
	}
	taskData, _ := common.Marshal(map[string]any{"status": status, "model": info.OriginModelName})
	c.Data(http.StatusOK, "application/json", publicBody)
	return upstreamID, taskData, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func normalizePublicStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "succeeded", "success", "done":
		return "completed"
	case "failed", "cancelled", "canceled", "expired":
		return "failed"
	case "processing", "running", "in_progress":
		return "processing"
	default:
		return "queued"
	}
}

func (a *TaskAdaptor) GetModelList() []string { return ModelList }
func (a *TaskAdaptor) GetChannelName() string { return ChannelName }

func (a *TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || strings.TrimSpace(taskID) == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/v1/videos/%s", strings.TrimRight(baseURL, "/"), taskID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	if client == nil {
		client = http.DefaultClient
	}
	return client.Do(req)
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	var result queryTask
	if err := common.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("unmarshal task result failed: %w", err)
	}
	status := firstNonEmpty(result.Status, result.Task.Status)
	progress := result.Progress
	if progress == 0 {
		progress = result.Task.Progress
	}
	videoURL := firstNonEmpty(result.VideoURL, result.Result.VideoURL, result.Result.URL, result.Task.VideoURL, result.Task.Result.VideoURL, result.Task.Result.URL)
	info := &relaycommon.TaskInfo{Code: 0}
	switch normalizePublicStatus(status) {
	case "completed":
		if videoURL == "" {
			return nil, fmt.Errorf("completed task has no video URL")
		}
		info.Status = model.TaskStatusSuccess
		info.Url = videoURL
	case "failed":
		info.Status = model.TaskStatusFailure
		info.Reason = "task failed"
		if result.Error != nil && strings.TrimSpace(result.Error.Message) != "" {
			info.Reason = result.Error.Message
		}
	case "processing":
		info.Status = model.TaskStatusInProgress
	default:
		if result.Completed && videoURL != "" {
			info.Status = model.TaskStatusSuccess
			info.Url = videoURL
		} else if result.Failed {
			info.Status = model.TaskStatusFailure
			info.Reason = "task failed"
		} else {
			info.Status = model.TaskStatusQueued
		}
	}
	if progress > 0 && progress <= 100 {
		info.Progress = fmt.Sprintf("%d%%", progress)
	}
	return info, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	progress := 0
	if value := strings.TrimSuffix(strings.TrimSpace(task.Progress), "%"); value != "" {
		progress, _ = strconv.Atoi(value)
	}
	status := "processing"
	completed, failed := false, false
	switch task.Status {
	case model.TaskStatusQueued, model.TaskStatusSubmitted:
		status = "queued"
	case model.TaskStatusSuccess:
		status, completed, progress = "completed", true, 100
	case model.TaskStatusFailure:
		status, failed, progress = "failed", true, 100
	}
	response := map[string]any{
		"task_id": task.TaskID, "id": task.TaskID, "status": status,
		"progress": progress, "completed": completed, "failed": failed,
		"query_endpoint": fmt.Sprintf("/v1/videos/%s", task.TaskID), "video_url": "",
	}
	if completed {
		response["video_url"] = taskcommon.BuildProxyURL(task.TaskID)
	}
	if failed && strings.TrimSpace(task.FailReason) != "" {
		response["raw"] = map[string]any{"error": map[string]any{"code": "upstream_error", "message": task.FailReason}}
	}
	return json.Marshal(response)
}
