package service

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRetryParamExcludedChannelIds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Set("use_channel", []string{"29", "invalid", "14"})

	param := &RetryParam{Ctx: ctx}
	require.Equal(t, []int{29, 14}, param.ExcludedChannelIds())
}
