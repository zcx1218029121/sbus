package g13762

// ! AFN01 初始化报文 数据单元为空,这里不提供工厂方法调用

const (
	Reset int = iota
	//参数区初始化
	ParameterAreaIsInitialized
	//数据区初始化
	DataAreaInitialization
)

// 解码AF01 的相关报文
// func decodeAF01(fn int, r io.Reader) (Packet, error) {
// 	// AF01的报文下发都是nil 上送的全部是确认和否认的报文
// 	return nil, nil
// }
