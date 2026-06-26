package common

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/stretchr/testify/require"
)

func TestGetEndpointTypesByChannelTypeUsesVideoEndpointForXaiVideoModels(t *testing.T) {
	endpoints := GetEndpointTypesByChannelType(constant.ChannelTypeXai, "grok-video-1.5-preview-10s")
	require.Equal(t, []constant.EndpointType{constant.EndpointTypeOpenAIVideo}, endpoints)
}

func TestGetEndpointTypesByChannelTypeKeepsTextEndpointsForNonVideoXaiModels(t *testing.T) {
	endpoints := GetEndpointTypesByChannelType(constant.ChannelTypeXai, "grok-3")
	require.Equal(t, []constant.EndpointType{
		constant.EndpointTypeOpenAI,
		constant.EndpointTypeOpenAIResponse,
	}, endpoints)
}

