package xai

import (
	"bytes"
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
	"github.com/pkg/errors"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type submitTask struct {
	ID            string `json:"id"`
	TaskID        string `json:"task_id"`
	RequestID     string `json:"request_id,omitempty"`
	Object        string `json:"object"`
	Model         string `json:"model"`
	Status        string `json:"status"`
	Progress      int    `json:"progress"`
	Seconds       string `json:"seconds,omitempty"`
	Size          string `json:"size,omitempty"`
	QueryEndpoint string `json:"query_endpoint,omitempty"`
}

type queryTask struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id,omitempty"`
	Status    string `json:"status"`
	Progress  int    `json:"progress"`
	Seconds   string `json:"seconds,omitempty"`
	Size      string `json:"size,omitempty"`
	VideoURL  string `json:"video_url,omitempty"`
	Completed bool   `json:"completed,omitempty"`
	Failed    bool   `json:"failed,omitempty"`
	Video     struct {
		URL string `json:"url"`
	} `json:"video,omitempty"`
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

type grokVideoAliasConfig struct {
	upstreamModel string
	duration      int
}

func resolveGrokVideoModel(modelName string) (grokVideoAliasConfig, bool) {
	switch strings.ToLower(strings.TrimSpace(modelName)) {
	case "grok-imagine-video":
		return grokVideoAliasConfig{upstreamModel: "grok-imagine-video"}, true
	case "grok-imagine-video-1.5-preview":
		return grokVideoAliasConfig{upstreamModel: "grok-imagine-video-1.5-preview"}, true
	case "grok-video-10s":
		return grokVideoAliasConfig{upstreamModel: "grok-imagine-video", duration: 10}, true
	case "grok-video-15s":
		return grokVideoAliasConfig{upstreamModel: "grok-imagine-video", duration: 15}, true
	case "grok-video-1.5-preview-10s":
		return grokVideoAliasConfig{upstreamModel: "grok-imagine-video-1.5-preview", duration: 10}, true
	case "grok-video-1.5-preview-15s":
		return grokVideoAliasConfig{upstreamModel: "grok-imagine-video-1.5-preview", duration: 15}, true
	default:
		return grokVideoAliasConfig{}, false
	}
}

func (a *TaskAdaptor) Init(info *relaycommon.RelayInfo) {
	a.apiKey = info.ApiKey
	a.baseURL = strings.TrimRight(info.ChannelBaseUrl, "/")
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
	if req.Duration <= 0 {
		if seconds, err := strconv.Atoi(strings.TrimSpace(req.Seconds)); err == nil && seconds > 0 {
			req.Duration = seconds
			c.Set("task_request", req)
		}
	}
	if strings.TrimSpace(req.Model) == "" {
		return service.TaskErrorWrapperLocal(fmt.Errorf("model field is required"), "missing_model", http.StatusBadRequest)
	}
	modelConfig, ok := resolveGrokVideoModel(req.Model)
	if !ok {
		return service.TaskErrorWrapperLocal(fmt.Errorf("unsupported xai video model: %s", req.Model), "invalid_model", http.StatusBadRequest)
	}
	info.UpstreamModelName = modelConfig.upstreamModel
	if modelConfig.duration > 0 {
		req.Duration = modelConfig.duration
		req.Seconds = strconv.Itoa(modelConfig.duration)
		c.Set("task_request", req)
	}

	// Normalize request-body billing params before pre-consume pricing runs.
	bodyBytes, err := common.Marshal(req)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	bodyBytes, err = normalizeXAIVideoSize(bodyBytes)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_size", http.StatusBadRequest)
	}
	info.BillingRequestInput = &billingexpr.RequestInput{
		Headers: info.RequestHeaders,
		Body:    bodyBytes,
	}
	return nil
}

func (a *TaskAdaptor) BuildRequestURL(info *relaycommon.RelayInfo) (string, error) {
	return fmt.Sprintf("%s/v1/videos/generations", a.baseURL), nil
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
	body, err := storage.Bytes()
	if err != nil {
		return nil, errors.Wrap(err, "read_body_bytes_failed")
	}

	if body, err = sjson.SetBytes(body, "model", info.UpstreamModelName); err != nil {
		return nil, errors.Wrap(err, "set_model_failed")
	}

	duration := gjson.GetBytes(body, "duration").Int()
	if duration <= 0 {
		if seconds := strings.TrimSpace(gjson.GetBytes(body, "seconds").String()); seconds != "" {
			duration64, parseErr := strconv.ParseInt(seconds, 10, 64)
			if parseErr == nil && duration64 > 0 {
				duration = duration64
			}
		}
	}
	if modelConfig, ok := resolveGrokVideoModel(info.OriginModelName); ok && modelConfig.duration > 0 {
		duration = int64(modelConfig.duration)
	}
	if duration > 0 {
		body, err = sjson.SetBytes(body, "duration", duration)
		if err != nil {
			return nil, errors.Wrap(err, "set_duration_failed")
		}
	}
	body, err = sjson.DeleteBytes(body, "seconds")
	if err != nil {
		return nil, errors.Wrap(err, "delete_seconds_failed")
	}

	body, err = normalizeXAIImageInputs(body)
	if err != nil {
		return nil, err
	}
	body, err = normalizeXAIVideoSize(body)
	if err != nil {
		return nil, err
	}

	return bytes.NewReader(body), nil
}

func normalizeXAIImageInputs(body []byte) ([]byte, error) {
	var err error
	image := gjson.GetBytes(body, "image")
	if image.Exists() && image.Type == gjson.String && strings.TrimSpace(image.String()) != "" {
		body, err = sjson.SetBytes(body, "image", map[string]string{"url": image.String()})
		if err != nil {
			return nil, errors.Wrap(err, "normalize_image_failed")
		}
	} else if imageURL := gjson.GetBytes(body, "image_url"); imageURL.Exists() && strings.TrimSpace(imageURL.String()) != "" {
		body, err = sjson.SetBytes(body, "image", map[string]string{"url": imageURL.String()})
		if err != nil {
			return nil, errors.Wrap(err, "set_image_failed")
		}
	} else if images := gjson.GetBytes(body, "images"); images.IsArray() {
		items := images.Array()
		if len(items) == 1 && strings.TrimSpace(items[0].String()) != "" {
			body, err = sjson.SetBytes(body, "image", map[string]string{"url": items[0].String()})
			if err != nil {
				return nil, errors.Wrap(err, "set_image_failed")
			}
		} else if len(items) > 1 && !gjson.GetBytes(body, "reference_images").Exists() {
			references := make([]map[string]string, 0, len(items))
			for _, item := range items {
				if value := strings.TrimSpace(item.String()); value != "" {
					references = append(references, map[string]string{"url": value})
				}
			}
			if len(references) > 0 {
				body, err = sjson.SetBytes(body, "reference_images", references)
				if err != nil {
					return nil, errors.Wrap(err, "set_reference_images_failed")
				}
			}
		}
	}

	if references := gjson.GetBytes(body, "reference_images"); references.IsArray() {
		items := references.Array()
		normalized := make([]any, 0, len(items))
		changed := false
		for _, item := range items {
			if item.Type == gjson.String {
				normalized = append(normalized, map[string]string{"url": item.String()})
				changed = true
				continue
			}
			var value any
			if unmarshalErr := common.Unmarshal([]byte(item.Raw), &value); unmarshalErr != nil {
				return nil, errors.Wrap(unmarshalErr, "normalize_reference_images_failed")
			}
			normalized = append(normalized, value)
		}
		if changed {
			body, err = sjson.SetBytes(body, "reference_images", normalized)
			if err != nil {
				return nil, errors.Wrap(err, "normalize_reference_images_failed")
			}
		}
	}

	body, err = sjson.DeleteBytes(body, "image_url")
	if err != nil {
		return nil, errors.Wrap(err, "delete_image_url_failed")
	}
	body, err = sjson.DeleteBytes(body, "images")
	if err != nil {
		return nil, errors.Wrap(err, "delete_images_failed")
	}
	return body, nil
}

func normalizeXAIVideoSize(body []byte) ([]byte, error) {
	size := strings.ToLower(strings.TrimSpace(gjson.GetBytes(body, "size").String()))
	if size == "" {
		return body, nil
	}

	aspectRatio := ""
	resolution := ""
	switch size {
	case "1280x720", "1920x1080":
		aspectRatio, resolution = "16:9", "720p"
	case "720x1280", "1080x1920":
		aspectRatio, resolution = "9:16", "720p"
	case "854x480":
		aspectRatio, resolution = "16:9", "480p"
	case "480x854":
		aspectRatio, resolution = "9:16", "480p"
	case "720x720", "1024x1024":
		aspectRatio, resolution = "1:1", "720p"
	default:
		return nil, fmt.Errorf("unsupported xai video size: %s", size)
	}

	var err error
	if !gjson.GetBytes(body, "aspect_ratio").Exists() {
		body, err = sjson.SetBytes(body, "aspect_ratio", aspectRatio)
		if err != nil {
			return nil, errors.Wrap(err, "set_aspect_ratio_failed")
		}
	}
	if !gjson.GetBytes(body, "resolution").Exists() {
		body, err = sjson.SetBytes(body, "resolution", resolution)
		if err != nil {
			return nil, errors.Wrap(err, "set_resolution_failed")
		}
	}
	body, err = sjson.DeleteBytes(body, "size")
	if err != nil {
		return nil, errors.Wrap(err, "delete_size_failed")
	}
	return body, nil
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

	upstreamID := strings.TrimSpace(submitResp.RequestID)
	if upstreamID == "" {
		upstreamID = strings.TrimSpace(submitResp.TaskID)
	}
	if upstreamID == "" {
		upstreamID = strings.TrimSpace(submitResp.ID)
	}
	if upstreamID == "" {
		return "", nil, service.TaskErrorWrapper(fmt.Errorf("task_id is empty"), "invalid_response", http.StatusInternalServerError)
	}

	submitResp.ID = info.PublicTaskID
	submitResp.TaskID = info.PublicTaskID
	submitResp.RequestID = ""
	submitResp.Model = info.OriginModelName
	if submitResp.Status == "" {
		submitResp.Status = "queued"
	}
	if submitResp.Seconds == "" && info.BillingRequestInput != nil {
		if duration := gjson.GetBytes(info.BillingRequestInput.Body, "duration"); duration.Exists() {
			submitResp.Seconds = duration.String()
		}
	}
	submitResp.QueryEndpoint = fmt.Sprintf("/v1/videos/%s", info.PublicTaskID)

	publicBody, err := common.Marshal(submitResp)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "marshal_response_failed", http.StatusInternalServerError)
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

	queryBase := strings.TrimRight(baseUrl, "/")
	if queryBase == "" {
		queryBase = a.baseURL
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/v1/videos/%s", queryBase, taskID), nil)
	if err != nil {
		return nil, err
	}
	bearerKey := strings.TrimSpace(key)
	if bearerKey == "" {
		bearerKey = a.apiKey
	}
	req.Header.Set("Authorization", "Bearer "+bearerKey)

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
	videoURL := strings.TrimSpace(resTask.VideoURL)
	if videoURL == "" {
		videoURL = strings.TrimSpace(resTask.Video.URL)
	}

	switch resTask.Status {
	case "queued", "pending":
		taskInfo.Status = model.TaskStatusQueued
	case "submitted":
		taskInfo.Status = model.TaskStatusSubmitted
	case "processing", "in_progress":
		taskInfo.Status = model.TaskStatusInProgress
	case "completed", "done":
		taskInfo.Status = model.TaskStatusSuccess
		taskInfo.Url = videoURL
	case "failed", "cancelled", "expired":
		taskInfo.Status = model.TaskStatusFailure
		if resTask.Error != nil && strings.TrimSpace(resTask.Error.Message) != "" {
			taskInfo.Reason = resTask.Error.Message
		} else {
			taskInfo.Reason = "task failed"
		}
	default:
		if resTask.Completed {
			taskInfo.Status = model.TaskStatusSuccess
			taskInfo.Url = videoURL
		} else if resTask.Failed {
			taskInfo.Status = model.TaskStatusFailure
			if resTask.Error != nil && strings.TrimSpace(resTask.Error.Message) != "" {
				taskInfo.Reason = resTask.Error.Message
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
		resp["error"] = map[string]any{
			"code":    "upstream_error",
			"message": task.FailReason,
		}
	}
	return common.Marshal(resp)
}
