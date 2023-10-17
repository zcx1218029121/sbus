package trcb

import (
	"sync"
	"trcb/logger"
)

var _ ChannelMap = (*ChannelsImpl)(nil)

type ChannelMap interface {
	//Add Channel
	Add(channel Channel)
	//Remove Channel by ChannelId
	Remove(channelId string)
	// Get channel by id
	Get(channelId string) (Channel, bool)
	All() []Channel
}

type ChannelsImpl struct {
	channels *sync.Map
}

func (c *ChannelsImpl) Add(channel Channel) {
	//check Channel Id
	if channel.ID() == "" {
		logger.WithFields(logger.Fields{
			"module": "ChannelsImpl",
		}).Error("channel id is required")
	}

	c.channels.Store(channel.ID(), channel)
}
func (c *ChannelsImpl) Remove(channelId string) {
	c.channels.Delete(channelId)
}
func (c *ChannelsImpl) Get(channelId string) (Channel, bool) {
	if channelId == "" {
		logger.WithFields(logger.Fields{
			"module": "ChannelsImpl",
		}).Error("channel id is required")
	}
	if val, ok := c.channels.Load(channelId); !ok {
		return nil, false
	} else {
		return val.(Channel), true
	}
}

//All return all Channel
func (c *ChannelsImpl) All() []Channel {
	arr := make([]Channel, 0)
	c.channels.Range(func(key, val interface{}) bool {
		arr = append(arr, val.(Channel))
		return true
	})
	return arr
}

// NewChannels NewChannels
func NewChannels(num int) ChannelMap {
	return &ChannelsImpl{
		channels: new(sync.Map),
	}
}
