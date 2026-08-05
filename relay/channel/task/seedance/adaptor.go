package seedance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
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
	"github.com/pkg/errors"
)

const normalizedRequestContextKey = "seedance_normalized_request"

var idempotencyNamespace = uuid.MustParse("59283d9c-743c-4de2-8624-332230d987d7")

type normalizedRequest struct {
	Model         string   `json:"model"`
	Prompt        string   `json:"prompt"`
	Duration      int      `json:"duration"`
	Resolution    string   `json:"resolution"`
	AspectRatio   string   `json:"aspect_ratio,omitempty"`
	Image         string   `json:"image,omitempty"`
	ImageTail     string   `json:"image_tail,omitempty"`
	Images        []string `json:"images,omitempty"`
	Video         any      `json:"video,omitempty"`
	Audio         any      `json:"audio,omitempty"`
	WithAudio     *bool    `json:"with_audio,omitempty"`
	GenerateAudio *bool    `json:"generate_audio,omitempty"`
}

type submitTask struct {
	Object     string `json:"object"`
	TaskID     string `json:"task_id"`
	Status     string `json:"status"`
	Model      string `json:"model"`
	Resolution string `json:"resolution"`
	Duration   int    `json:"duration"`
	Billing    struct {
		EstimatedCost float64 `json:"estimated_cost"`
	} `json:"billing"`
}

type queryTask struct {
	TaskID string `json:"task_id"`
	Status string `json:"status"`
	Result struct {
		VideoURL string `json:"video_url"`
	} `json:"result"`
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
		Model:    req.Model,
		Prompt:   req.Prompt,
		Image:    req.Image,
		Images:   req.Images,
		Duration: req.Duration,
		Metadata: map[string]any{"resolution": req.Resolution, "aspect_ratio": req.AspectRatio},
	})
	c.Set(normalizedRequestContextKey, req)

	billingBody, err := common.Marshal(req)
	if err != nil {
		return service.TaskErrorWrapperLocal(err, "invalid_request", http.StatusBadRequest)
	}
	info.BillingRequestInput = &billingexpr.RequestInput{
		Headers: info.RequestHeaders,
		Body:    billingBody,
	}
	return nil
}

func normalizeRequest(body []byte) (normalizedRequest, error) {
	var raw map[string]json.RawMessage
	if err := common.Unmarshal(body, &raw); err != nil {
		return normalizedRequest{}, fmt.Errorf("request body must be valid JSON")
	}

	allowed := map[string]bool{
		"model": true, "prompt": true, "duration": true, "resolution": true,
		"aspect_ratio": true, "image": true, "image_url": true, "image_tail": true,
		"images": true, "video": true, "audio": true,
		"with_audio": true, "generate_audio": true,
	}
	for field := range raw {
		if !allowed[field] {
			return normalizedRequest{}, fmt.Errorf("unsupported field: %s", field)
		}
	}

	var req normalizedRequest
	if err := decodeString(raw["model"], &req.Model); err != nil {
		return normalizedRequest{}, fmt.Errorf("model must be a string")
	}
	req.Model = strings.ToLower(strings.TrimSpace(req.Model))
	if !isSupportedModel(req.Model) {
		return normalizedRequest{}, fmt.Errorf("unsupported Seedance model: %s", req.Model)
	}
	if err := decodeString(raw["prompt"], &req.Prompt); err != nil || strings.TrimSpace(req.Prompt) == "" {
		return normalizedRequest{}, fmt.Errorf("prompt is required")
	}
	req.Prompt = strings.TrimSpace(req.Prompt)

	req.Duration = 5
	if value, ok := raw["duration"]; ok {
		if err := common.Unmarshal(value, &req.Duration); err != nil {
			return normalizedRequest{}, fmt.Errorf("duration must be an integer")
		}
	}
	if req.Duration < 4 || req.Duration > 15 {
		return normalizedRequest{}, fmt.Errorf("duration must be between 4 and 15 seconds")
	}

	req.Resolution = "720p"
	if value, ok := raw["resolution"]; ok {
		if err := decodeString(value, &req.Resolution); err != nil {
			return normalizedRequest{}, fmt.Errorf("resolution must be a string")
		}
		req.Resolution = strings.ToLower(strings.TrimSpace(req.Resolution))
	}
	if !supportsResolution(req.Model, req.Resolution) {
		return normalizedRequest{}, fmt.Errorf("resolution %s is not supported by model %s", req.Resolution, req.Model)
	}

	if value, ok := raw["aspect_ratio"]; ok {
		if err := decodeString(value, &req.AspectRatio); err != nil {
			return normalizedRequest{}, fmt.Errorf("aspect_ratio must be a string")
		}
		req.AspectRatio = strings.ToLower(strings.TrimSpace(req.AspectRatio))
		if !contains([]string{"16:9", "9:16", "3:4", "4:3", "1:1", "21:9", "adaptive"}, req.AspectRatio) {
			return normalizedRequest{}, fmt.Errorf("unsupported aspect_ratio: %s", req.AspectRatio)
		}
	}

	imageRaw := raw["image"]
	if len(imageRaw) == 0 {
		imageRaw = raw["image_url"]
	}
	var err error
	if len(imageRaw) > 0 {
		req.Image, err = normalizeMediaReference(imageRaw)
		if err != nil {
			return normalizedRequest{}, fmt.Errorf("invalid image: %w", err)
		}
	}
	if len(raw["image_tail"]) > 0 {
		req.ImageTail, err = normalizeMediaReference(raw["image_tail"])
		if err != nil {
			return normalizedRequest{}, fmt.Errorf("invalid image_tail: %w", err)
		}
	}
	if len(raw["images"]) > 0 {
		req.Images, err = normalizeMediaReferenceList(raw["images"], 9)
		if err != nil {
			return normalizedRequest{}, fmt.Errorf("invalid images: %w", err)
		}
	}
	if len(raw["video"]) > 0 {
		req.Video, err = normalizeVideoReferences(raw["video"])
		if err != nil {
			return normalizedRequest{}, fmt.Errorf("invalid video: %w", err)
		}
	}
	audioRaw := raw["audio"]
	if len(audioRaw) > 0 {
		req.Audio, err = normalizeAudioReferences(audioRaw)
		if err != nil {
			return normalizedRequest{}, fmt.Errorf("invalid audio: %w", err)
		}
		if req.Image == "" && req.ImageTail == "" && len(req.Images) == 0 && req.Video == nil {
			return normalizedRequest{}, fmt.Errorf("audio requires at least one image or video reference")
		}
	}
	if value, ok := raw["with_audio"]; ok {
		var withAudio bool
		if err := common.Unmarshal(value, &withAudio); err != nil {
			return normalizedRequest{}, fmt.Errorf("with_audio must be a boolean")
		}
		req.WithAudio = &withAudio
	}
	if value, ok := raw["generate_audio"]; ok {
		var generateAudio bool
		if err := common.Unmarshal(value, &generateAudio); err != nil {
			return normalizedRequest{}, fmt.Errorf("generate_audio must be a boolean")
		}
		req.GenerateAudio = &generateAudio
	}
	return req, nil
}

func decodeString(raw json.RawMessage, target *string) error {
	if len(raw) == 0 {
		return nil
	}
	return common.Unmarshal(raw, target)
}

func normalizeMediaReference(raw json.RawMessage) (string, error) {
	var direct string
	if err := common.Unmarshal(raw, &direct); err == nil {
		if err := validatePublicHTTPSURL(direct); err != nil {
			return "", err
		}
		return strings.TrimSpace(direct), nil
	}

	var object struct {
		URL string `json:"url"`
	}
	if err := common.Unmarshal(raw, &object); err != nil || strings.TrimSpace(object.URL) == "" {
		return "", fmt.Errorf("must be an HTTPS URL or an object containing url")
	}
	if err := validatePublicHTTPSURL(object.URL); err != nil {
		return "", err
	}
	return strings.TrimSpace(object.URL), nil
}

func normalizeMediaReferenceList(raw json.RawMessage, max int) ([]string, error) {
	var items []json.RawMessage
	if err := common.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("must be an array")
	}
	if len(items) == 0 || len(items) > max {
		return nil, fmt.Errorf("must contain between 1 and %d items", max)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		value, err := normalizeMediaReference(item)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func normalizeVideoReferences(raw json.RawMessage) (any, error) {
	if value, err := normalizeMediaReference(raw); err == nil {
		return value, nil
	}
	values, err := normalizeMediaReferenceList(raw, 3)
	if err != nil {
		return nil, fmt.Errorf("must be an HTTPS URL or an array with at most 3 URLs")
	}
	return values, nil
}

func normalizeAudioReferences(raw json.RawMessage) (any, error) {
	if value, err := normalizeMediaReference(raw); err == nil {
		return value, nil
	}
	values, err := normalizeMediaReferenceList(raw, 3)
	if err != nil {
		return nil, fmt.Errorf("must be an HTTPS URL or an array with at most 3 URLs")
	}
	return values, nil
}

func validatePublicHTTPSURL(value string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return fmt.Errorf("must be a public HTTPS URL")
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return fmt.Errorf("must be a public HTTPS URL")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
			return fmt.Errorf("must be a public HTTPS URL")
		}
	}
	return nil
}

func isSupportedModel(modelName string) bool {
	return contains(ModelList, modelName)
}

func supportsResolution(modelName, resolution string) bool {
	if modelName == "seedance-2.0" {
		return contains([]string{"480p", "720p", "1080p"}, resolution)
	}
	return false
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func (a *TaskAdaptor) BuildRequestURL(_ *relaycommon.RelayInfo) (string, error) {
	return fmt.Sprintf("%s/api/v1/video-tasks", a.baseURL), nil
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
	req.Model = info.UpstreamModelName
	body, err := common.Marshal(req)
	if err != nil {
		return nil, errors.Wrap(err, "marshal request failed")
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
	upstreamID := strings.TrimSpace(upstream.TaskID)
	if upstreamID == "" {
		return "", nil, service.TaskErrorWrapper(fmt.Errorf("task_id is empty"), "invalid_response", http.StatusInternalServerError)
	}

	status := "queued"
	if strings.EqualFold(upstream.Status, "running") {
		status = "processing"
	}
	public := map[string]any{
		"object":         "video_task",
		"id":             info.PublicTaskID,
		"task_id":        info.PublicTaskID,
		"status":         status,
		"progress":       20,
		"model":          info.OriginModelName,
		"query_endpoint": fmt.Sprintf("/v1/videos/%s", info.PublicTaskID),
	}
	publicBody, err := common.Marshal(public)
	if err != nil {
		return "", nil, service.TaskErrorWrapper(err, "marshal_response_failed", http.StatusInternalServerError)
	}
	taskData := map[string]any{
		"object":     upstream.Object,
		"status":     upstream.Status,
		"model":      info.OriginModelName,
		"resolution": upstream.Resolution,
		"duration":   upstream.Duration,
	}
	if hasReferenceVideo(info) {
		taskData["mix"] = true
		if customerCost := quotedCustomerCost(info, upstream.Billing.EstimatedCost); customerCost > 0 {
			taskData["quoted_customer_cost"] = customerCost
		}
	}
	sanitizedData, _ := common.Marshal(taskData)
	c.Data(http.StatusOK, "application/json", publicBody)
	return upstreamID, sanitizedData, nil
}

const (
	seedancePurchaseMultiplier = 0.85
	seedanceSaleMultiplier     = 0.88
)

func hasReferenceVideo(info *relaycommon.RelayInfo) bool {
	if info == nil || info.BillingRequestInput == nil || len(info.BillingRequestInput.Body) == 0 {
		return false
	}
	var request map[string]json.RawMessage
	if err := common.Unmarshal(info.BillingRequestInput.Body, &request); err != nil {
		return false
	}
	video, ok := request["video"]
	return ok && len(bytes.TrimSpace(video)) > 0 && string(bytes.TrimSpace(video)) != "null"
}

func quotedCustomerCost(info *relaycommon.RelayInfo, providerEstimatedCost float64) float64 {
	if !hasReferenceVideo(info) || providerEstimatedCost <= 0 {
		return 0
	}
	return providerEstimatedCost * seedanceSaleMultiplier / seedancePurchaseMultiplier
}

func (a *TaskAdaptor) AdjustBillingOnSubmit(info *relaycommon.RelayInfo, taskData []byte) map[string]float64 {
	if !hasReferenceVideo(info) || info == nil || info.PriceData.ModelPrice <= 0 {
		return nil
	}
	var data struct {
		QuotedCustomerCost float64 `json:"quoted_customer_cost"`
	}
	if err := common.Unmarshal(taskData, &data); err != nil || data.QuotedCustomerCost <= 0 {
		common.SysLog("seedance mix submit response missing a usable provider quote; keeping generated-duration charge")
		return nil
	}
	return map[string]float64{
		"mix_quote_ratio": data.QuotedCustomerCost / info.PriceData.ModelPrice,
	}
}

func (a *TaskAdaptor) GetModelList() []string {
	return ModelList
}

func (a *TaskAdaptor) GetChannelName() string {
	return ChannelName
}

func (a *TaskAdaptor) FetchTask(baseURL, key string, body map[string]any, proxy string) (*http.Response, error) {
	taskID, ok := body["task_id"].(string)
	if !ok || strings.TrimSpace(taskID) == "" {
		return nil, fmt.Errorf("invalid task_id")
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/video-tasks/%s", strings.TrimRight(baseURL, "/"), url.PathEscape(taskID)), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(key))

	client, err := service.GetHttpClientWithProxy(proxy)
	if err != nil {
		return nil, fmt.Errorf("new proxy http client failed: %w", err)
	}
	return client.Do(req)
}

func (a *TaskAdaptor) ParseTaskResult(respBody []byte) (*relaycommon.TaskInfo, error) {
	var upstream queryTask
	if err := common.Unmarshal(respBody, &upstream); err != nil {
		return nil, errors.Wrap(err, "unmarshal task result failed")
	}

	result := &relaycommon.TaskInfo{Code: 0}
	switch strings.ToLower(strings.TrimSpace(upstream.Status)) {
	case "queued":
		result.Status = model.TaskStatusQueued
	case "running":
		result.Status = model.TaskStatusInProgress
	case "succeeded":
		result.Status = model.TaskStatusSuccess
		result.Url = strings.TrimSpace(upstream.Result.VideoURL)
		if result.Url == "" {
			return nil, fmt.Errorf("succeeded task has no video URL")
		}
	case "failed":
		result.Status = model.TaskStatusFailure
		result.Reason = "video generation failed"
		if upstream.Error != nil && strings.TrimSpace(upstream.Error.Message) != "" {
			result.Reason = upstream.Error.Message
		}
	default:
		return nil, fmt.Errorf("unsupported upstream task status")
	}
	return result, nil
}

func (a *TaskAdaptor) ConvertToOpenAIVideo(task *model.Task) ([]byte, error) {
	progress := 0
	if value := strings.TrimSuffix(strings.TrimSpace(task.Progress), "%"); value != "" {
		progress, _ = strconv.Atoi(value)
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
		progress = 100
	case model.TaskStatusFailure:
		status = "failed"
		failed = true
		progress = 100
	}

	response := map[string]any{
		"task_id":        task.TaskID,
		"id":             task.TaskID,
		"status":         status,
		"progress":       progress,
		"completed":      completed,
		"failed":         failed,
		"query_endpoint": fmt.Sprintf("/v1/videos/%s", task.TaskID),
		"video_url":      "",
	}
	if completed {
		response["video_url"] = taskcommon.BuildProxyURL(task.TaskID)
	}
	if failed && strings.TrimSpace(task.FailReason) != "" {
		response["error"] = map[string]any{
			"code":    "upstream_error",
			"message": task.FailReason,
		}
	}
	return common.Marshal(response)
}
