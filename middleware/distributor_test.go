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
	ctx.Set(constant.ContextKeyTokenModelLimitEnabled, true)
	ctx.Set(constant.ContextKeyTokenModelLimit, map[string]bool{
		"grok-video-1.5-preview-10s": true,
	})

	Distribute()(ctx)

	require.False(t, ctx.IsAborted())
	require.NotEqual(t, http.StatusForbidden, recorder.Code)
}
