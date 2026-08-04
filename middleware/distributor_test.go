package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestDistributeAllowsVideoFetchWithTokenModelLimits(t *testing.T) {
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task_demo", nil)
	ctx.Set(string(constant.ContextKeyTokenModelLimitEnabled), true)
	ctx.Set(string(constant.ContextKeyTokenModelLimit), map[string]bool{
		"grok-video-1.5-preview-10s": true,
	})

	Distribute()(ctx)

	require.False(t, ctx.IsAborted())
	require.NotEqual(t, http.StatusForbidden, recorder.Code)
}

func TestExtractModelNameFromGeminiPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "generate content path with dotted image model",
			path: "/v1beta/models/gemini-3.1-flash-image-preview-pcs:generateContent",
			want: "gemini-3.1-flash-image-preview-pcs",
		},
		{
			name: "stream generate content path",
			path: "/v1/models/gemini-3-pro-image-preview-pcs:streamGenerateContent",
			want: "gemini-3-pro-image-preview-pcs",
		},
		{
			name: "model path without action",
			path: "/v1beta/models/gemini-3.1-flash-image-preview-pcs",
			want: "gemini-3.1-flash-image-preview-pcs",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, extractModelNameFromGeminiPath(tt.path))
		})
	}
}
