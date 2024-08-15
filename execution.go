package trcb

type Execution interface {
	// 执行器
	Exec(des string, payload string, params map[string]string) (bool, string, int, error)
}
