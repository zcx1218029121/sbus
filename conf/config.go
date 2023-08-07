package conf

// Config 全局配置文件
type Config struct {
	Local Local
	Zap   Zap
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
