package configsvc

import "trcb"

// Runtime 把配置变更应用到真实运行时。
//
// 只操作单个模型：关闭旧任务 -> 构建新任务 -> 启动循环。
// 其他模型的采集不受影响。
//
// 注意：Shutdown() 只是置标志位，旧循环要等当前一轮采集结束才真正退出。
// 因此重建期间新旧循环会有短暂重叠（与原配置热更新行为一致）。
type Runtime struct {
	// DMS 采集任务注册表（global.GVA_DMS）
	DMS trcb.DeviceModels
	// Build 由装配层注入，避免 configsvc 反向依赖 core
	Build func(m trcb.Model) (trcb.DeviceModel, bool)
}

var _ Applier = (*Runtime)(nil)

// Apply 重建单个模型的采集任务。
func (r *Runtime) Apply(m trcb.Model) bool {
	if r.DMS == nil || r.Build == nil {
		return false
	}

	// 先停旧的
	r.Remove(m.ID)

	dm, ok := r.Build(m)
	if !ok || dm == nil {
		return false
	}
	go dm.ReadLoop()
	r.DMS.Add(dm)
	return true
}

// Remove 停止并移除指定模型的采集任务。
func (r *Runtime) Remove(id string) bool {
	if r.DMS == nil {
		return false
	}
	old, ok := r.DMS.Get(id)
	if !ok || old == nil {
		return false
	}
	old.Shutdown()
	r.DMS.Remove(id)
	return true
}
