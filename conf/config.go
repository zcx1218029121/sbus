package conf

// Config 全局配置文件
type Config struct {
	Local   Local
	Devices map[string]Device
}

// Local 本地tcp端口及标识信息
type Local struct {
	//端口
	Port string
	//项目名称
	Name string
	//版本信息
	Version string
}
type Device struct {
	ID string
	// 设备地址
	Address string
	// 设备元数据
	Meta map[string]string
}
