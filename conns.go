package trcb

type ConnWrapperMap interface {
	//Add Channel
	Add(id string, channel Conn)
	//Remove Channel by ChannelId
	Remove(lId string)
	// Get channel by id
	Get(channelId string) (Conn, bool)
	All() []Conn
}
