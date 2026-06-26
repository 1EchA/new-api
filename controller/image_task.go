package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

const (
	imageTaskActionGenerate = "image_generate"
	imageTaskPlatform       = constant.TaskPlatform("image")
	imageTaskHTTPTimeout    = 30 * time.Minute
)

type imageTaskCreateResponse struct {
	ID            string `json:"id"`
	TaskID        string `json:"task_id"`
	Object        string `json:"object"`
	Status        string `json:"status"`
	CreatedAt     int64  `json:"created_at"`
	QueryEndpoint string `json:"query_endpoint"`
}

type imageTaskStatusResponse struct {
	ID            string             `json:"id"`
	TaskID        string             `json:"task_id"`
	Object        string             `json:"object"`
	Status        string             `json:"status"`
	CreatedAt     int64              `json:"created_at"`
	CompletedAt   int64              `json:"completed_at,omitempty"`
	Progress      string             `json:"progress,omitempty"`
	Error         *types.OpenAIError `json:"error,omitempty"`
	Response      *dto.ImageResponse `json:"response,omitempty"`
	QueryEndpoint string             `json:"query_endpoint"`
}

type openAIErrorEnvelope struct {
	Error types.OpenAIError `json:"error"`
}

// CreateImageGenerationTask wraps the existing synchronous image generation
// relay in a local task record. Billing and request logs are still produced by
// the normal /v1/images/generations call made by the background worker.
func CreateImageGenerationTask(c *gin.Context) {
	if !strings.HasPrefix(c.GetHeader("Content-Type"), gin.MIMEJSON) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": types.OpenAIError{
				Message: "image generation tasks only support application/json requests",
				Type:    string(types.ErrorTypeNewAPIError),
				Code:    types.ErrorCodeInvalidRequest,
			},
		})
		return
	}

	storage, err := common.GetBodyStorage(c)
	if err != nil {
		status := http.StatusBadRequest
		if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		c.JSON(status, gin.H{
			"error": types.OpenAIError{
				Message: common.MaskSensitiveInfo(err.Error()),
				Type:    string(types.ErrorTypeNewAPIError),
				Code:    types.ErrorCodeReadRequestBodyFailed,
			},
		})
		return
	}
	requestBody, err := storage.Bytes()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": types.OpenAIError{
				Message: common.MaskSensitiveInfo(err.Error()),
				Type:    string(types.ErrorTypeNewAPIError),
				Code:    types.ErrorCodeReadRequestBodyFailed,
			},
		})
		return
	}

	var imageReq dto.ImageRequest
	if err := common.Unmarshal(requestBody, &imageReq); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": types.OpenAIError{
				Message: "invalid JSON request body",
				Type:    string(types.ErrorTypeNewAPIError),
				Code:    types.ErrorCodeInvalidRequest,
			},
		})
		return
	}

	now := time.Now().Unix()
	task := &model.Task{
		CreatedAt:  now,
		UpdatedAt:  now,
		TaskID:     model.GenerateTaskID(),
		Platform:   imageTaskPlatform,
		UserId:     c.GetInt("id"),
		Group:      common.GetContextKeyString(c, constant.ContextKeyUsingGroup),
		ChannelId:  0,
		Quota:      0,
		Action:     imageTaskActionGenerate,
		Status:     model.TaskStatusQueued,
		SubmitTime: now,
		Progress:   "0%",
		Properties: model.Properties{
			OriginModelName: imageReq.Model,
		},
	}
	if err := task.Insert(); err != nil {
		logger.LogError(c, fmt.Sprintf("insert image task error: %s", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": types.OpenAIError{
				Message: "failed to create image task",
				Type:    string(types.ErrorTypeNewAPIError),
				Code:    types.ErrorCodeBadResponse,
			},
		})
		return
	}

	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		authHeader = c.GetHeader("x-api-key")
	}
	contentType := c.GetHeader("Content-Type")
	requestID := c.GetString(common.RequestIdKey)
	go runImageGenerationTask(context.Background(), task.TaskID, authHeader, contentType, requestBody, requestID)

	c.JSON(http.StatusAccepted, imageTaskCreateResponse{
		ID:            task.TaskID,
		TaskID:        task.TaskID,
		Object:        "image.generation.task",
		Status:        imageTaskStatusForClient(task.Status),
		CreatedAt:     task.CreatedAt,
		QueryEndpoint: imageTaskQueryEndpoint(task.TaskID),
	})
}

func GetImageGenerationTask(c *gin.Context) {
	taskID := c.Param("task_id")
	task, exists, err := model.GetByTaskId(c.GetInt("id"), taskID)
	if err != nil {
		logger.LogError(c, fmt.Sprintf("get image task error: %s", err.Error()))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": types.OpenAIError{
				Message: "failed to get image task",
				Type:    string(types.ErrorTypeNewAPIError),
				Code:    types.ErrorCodeQueryDataError,
			},
		})
		return
	}
	if !exists || task.Platform != imageTaskPlatform || task.Action != imageTaskActionGenerate {
		c.JSON(http.StatusNotFound, gin.H{
			"error": types.OpenAIError{
				Message: "image task not found",
				Type:    string(types.ErrorTypeNewAPIError),
				Code:    types.ErrorCodeInvalidRequest,
			},
		})
		return
	}

	c.JSON(http.StatusOK, newImageTaskStatusResponse(task))
}

func runImageGenerationTask(ctx context.Context, taskID string, authHeader string, contentType string, requestBody []byte, requestID string) {
	task, exists, err := model.GetByOnlyTaskId(taskID)
	if err != nil || !exists {
		if err != nil {
			logger.LogError(ctx, fmt.Sprintf("load image task %s failed: %s", taskID, err.Error()))
		}
		return
	}

	now := time.Now().Unix()
	task.Status = model.TaskStatusInProgress
	task.Progress = "10%"
	task.StartTime = now
	task.UpdatedAt = now
	if err := task.Update(); err != nil {
		logger.LogError(ctx, fmt.Sprintf("mark image task %s in progress failed: %s", taskID, err.Error()))
		return
	}

	respBody, statusCode, err := callLocalImageGeneration(ctx, authHeader, contentType, requestBody, requestID)
	now = time.Now().Unix()
	if err != nil {
		failImageTask(ctx, task, now, err.Error(), nil)
		return
	}
	if statusCode >= http.StatusBadRequest {
		failImageTask(ctx, task, now, errorMessageFromOpenAIEnvelope(respBody, statusCode), respBody)
		return
	}

	var imageResp dto.ImageResponse
	if err := common.Unmarshal(respBody, &imageResp); err != nil {
		failImageTask(ctx, task, now, "failed to parse image response", respBody)
		return
	}

	task.Status = model.TaskStatusSuccess
	task.Progress = "100%"
	task.FinishTime = now
	task.UpdatedAt = now
	task.Data = json.RawMessage(respBody)
	if err := task.Update(); err != nil {
		logger.LogError(ctx, fmt.Sprintf("finish image task %s failed: %s", task.TaskID, err.Error()))
	}
}

func callLocalImageGeneration(ctx context.Context, authHeader string, contentType string, requestBody []byte, requestID string) ([]byte, int, error) {
	baseURL := strings.TrimRight(os.Getenv("IMAGE_TASK_INTERNAL_BASE_URL"), "/")
	if baseURL == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = fmt.Sprintf("%d", *common.Port)
		}
		baseURL = "http://127.0.0.1:" + port
	}

	reqCtx, cancel := context.WithTimeout(ctx, imageTaskHTTPTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, baseURL+"/v1/images/generations", bytes.NewReader(requestBody))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	if requestID != "" {
		req.Header.Set(common.RequestIdKey, requestID)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func failImageTask(ctx context.Context, task *model.Task, now int64, reason string, responseBody []byte) {
	task.Status = model.TaskStatusFailure
	task.Progress = "100%"
	task.FinishTime = now
	task.UpdatedAt = now
	task.FailReason = common.MaskSensitiveInfo(reason)
	if len(responseBody) > 0 && json.Valid(responseBody) {
		task.Data = json.RawMessage(responseBody)
	}
	if err := task.Update(); err != nil {
		logger.LogError(ctx, fmt.Sprintf("fail image task %s update failed: %s", task.TaskID, err.Error()))
	}
}

func newImageTaskStatusResponse(task *model.Task) imageTaskStatusResponse {
	resp := imageTaskStatusResponse{
		ID:            task.TaskID,
		TaskID:        task.TaskID,
		Object:        "image.generation.task",
		Status:        imageTaskStatusForClient(task.Status),
		CreatedAt:     task.CreatedAt,
		CompletedAt:   task.FinishTime,
		Progress:      task.Progress,
		QueryEndpoint: imageTaskQueryEndpoint(task.TaskID),
	}
	if task.Status == model.TaskStatusSuccess && len(task.Data) > 0 {
		var imageResp dto.ImageResponse
		if err := common.Unmarshal(task.Data, &imageResp); err == nil {
			resp.Response = &imageResp
		}
	}
	if task.Status == model.TaskStatusFailure {
		openAIError := openAIErrorFromTask(task)
		resp.Error = &openAIError
	}
	return resp
}

func imageTaskStatusForClient(status model.TaskStatus) string {
	switch status {
	case model.TaskStatusQueued, model.TaskStatusSubmitted, model.TaskStatusNotStart:
		return "queued"
	case model.TaskStatusInProgress:
		return "in_progress"
	case model.TaskStatusSuccess:
		return "completed"
	case model.TaskStatusFailure:
		return "failed"
	default:
		return "unknown"
	}
}

func imageTaskQueryEndpoint(taskID string) string {
	return "/v1/images/generations/tasks/" + taskID
}

func openAIErrorFromTask(task *model.Task) types.OpenAIError {
	if len(task.Data) > 0 {
		var envelope openAIErrorEnvelope
		if err := common.Unmarshal(task.Data, &envelope); err == nil && envelope.Error.Message != "" {
			envelope.Error.Message = common.MaskSensitiveInfo(envelope.Error.Message)
			return envelope.Error
		}
	}
	message := task.FailReason
	if message == "" {
		message = "image task failed"
	}
	return types.OpenAIError{
		Message: common.MaskSensitiveInfo(message),
		Type:    string(types.ErrorTypeNewAPIError),
		Code:    types.ErrorCodeBadResponse,
	}
}

func errorMessageFromOpenAIEnvelope(body []byte, statusCode int) string {
	var envelope openAIErrorEnvelope
	if err := common.Unmarshal(body, &envelope); err == nil && envelope.Error.Message != "" {
		return envelope.Error.Message
	}
	if len(bytes.TrimSpace(body)) > 0 {
		return string(body)
	}
	return fmt.Sprintf("image generation failed with status %d", statusCode)
}
