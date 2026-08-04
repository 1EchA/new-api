package relay

import (
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	taskseedance "github.com/QuantumNous/new-api/relay/channel/task/seedance"
	taskxai "github.com/QuantumNous/new-api/relay/channel/task/xai"
	"github.com/stretchr/testify/require"
)

func TestGetTaskAdaptorSupportsXaiVideoPlatform(t *testing.T) {
	adaptor := GetTaskAdaptor(constant.TaskPlatform("48"))
	require.NotNil(t, adaptor)
	require.IsType(t, &taskxai.TaskAdaptor{}, adaptor)
}

func TestGetTaskAdaptorSupportsXaiVideoPlatformConstant(t *testing.T) {
	adaptor := GetTaskAdaptor(constant.TaskPlatform(strconv.Itoa(constant.ChannelTypeXai)))
	require.NotNil(t, adaptor)
	require.IsType(t, &taskxai.TaskAdaptor{}, adaptor)
}

func TestGetTaskAdaptorSupportsSeedancePlatform(t *testing.T) {
	adaptor := GetTaskAdaptor(constant.TaskPlatform(strconv.Itoa(constant.ChannelTypeSeedance)))
	require.NotNil(t, adaptor)
	require.IsType(t, &taskseedance.TaskAdaptor{}, adaptor)
}

func TestGetTaskAdaptorSupportsWxArtPlatform(t *testing.T) {
	adaptor := GetTaskAdaptor(constant.TaskPlatform(strconv.Itoa(constant.ChannelTypeWxArt)))
	require.NotNil(t, adaptor)
	require.Equal(t, "wxart", adaptor.GetChannelName())
	require.Contains(t, adaptor.GetModelList(), "grok-imagine-video-1.5-preview-t")
}

func TestTaskSubmitAcceptsAnySuccessful2xxStatus(t *testing.T) {
	require.True(t, isSuccessfulTaskSubmitStatus(200))
	require.True(t, isSuccessfulTaskSubmitStatus(201))
	require.True(t, isSuccessfulTaskSubmitStatus(202))
	require.True(t, isSuccessfulTaskSubmitStatus(204))
	require.False(t, isSuccessfulTaskSubmitStatus(199))
	require.False(t, isSuccessfulTaskSubmitStatus(300))
	require.False(t, isSuccessfulTaskSubmitStatus(400))
}
