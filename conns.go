package trcb

type ConnWrapperMap interface {
	//Add Channel
	Add(id string, channel ConnWrapper)
	//Remove Channel by ChannelId
	Remove(lId string)
	// Get channel by id
	Get(channelId string) (ConnWrapper, bool)
	All() []ConnWrapper
}
