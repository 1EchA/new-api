package model

import (
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func retryTestChannel(id int, priority int64) *Channel {
	weight := uint(100)
	return &Channel{Id: id, Priority: &priority, Weight: &weight}
}

func TestGetRandomSatisfiedChannelExcludesUsedChannels(t *testing.T) {
	oldMemoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = true
	t.Cleanup(func() { common.MemoryCacheEnabled = oldMemoryCacheEnabled })

	channelSyncLock.Lock()
	oldGroups := group2model2channels
	oldChannels := channelsIDM
	group2model2channels = map[string]map[string][]int{
		"retry-test": {"image-test": {290001, 140001}},
	}
	channelsIDM = map[int]*Channel{
		290001: retryTestChannel(290001, 10),
		140001: retryTestChannel(140001, 5),
	}
	channelSyncLock.Unlock()
	t.Cleanup(func() {
		channelSyncLock.Lock()
		group2model2channels = oldGroups
		channelsIDM = oldChannels
		channelSyncLock.Unlock()
	})

	channel, err := GetRandomSatisfiedChannel("retry-test", "image-test", 1, 290001)
	require.NoError(t, err)
	require.NotNil(t, channel)
	require.Equal(t, 140001, channel.Id)

	channel, err = GetRandomSatisfiedChannel("retry-test", "image-test", 1, 290001, 140001)
	require.NoError(t, err)
	require.Nil(t, channel)
}

func TestGetChannelDatabasePathExcludesUsedChannels(t *testing.T) {
	const (
		group       = "retry-db-test"
		modelName   = "image-retry-db-test"
		primaryID   = 290002
		alternateID = 140002
	)

	for _, channel := range []*Channel{
		{Id: primaryID, Key: "test", Status: common.ChannelStatusEnabled, Name: fmt.Sprintf("channel-%d", primaryID)},
		{Id: alternateID, Key: "test", Status: common.ChannelStatusEnabled, Name: fmt.Sprintf("channel-%d", alternateID)},
	} {
		require.NoError(t, DB.Create(channel).Error)
	}
	highPriority := int64(10)
	lowPriority := int64(5)
	require.NoError(t, DB.Create(&Ability{Group: group, Model: modelName, ChannelId: primaryID, Enabled: true, Priority: &highPriority, Weight: 100}).Error)
	require.NoError(t, DB.Create(&Ability{Group: group, Model: modelName, ChannelId: alternateID, Enabled: true, Priority: &lowPriority, Weight: 100}).Error)
	t.Cleanup(func() {
		DB.Where("channel_id IN ?", []int{primaryID, alternateID}).Delete(&Ability{})
		DB.Where("id IN ?", []int{primaryID, alternateID}).Delete(&Channel{})
	})

	channel, err := GetChannel(group, modelName, 1, primaryID)
	require.NoError(t, err)
	require.NotNil(t, channel)
	require.Equal(t, alternateID, channel.Id)
}
