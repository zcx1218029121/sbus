package trcb

type ConnWapperMap interface {
	//Add Channel
	Add(channel ConnWapper)
	//Remove Channel by ChannelId
	Remove(lId string)
	// Get channel by id
	Get(channelId string) (ConnWapper, bool)
	All() []ConnWapper
}
