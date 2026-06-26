package relay

import (
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/constant"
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
