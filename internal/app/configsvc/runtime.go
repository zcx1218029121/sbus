package configsvc

import (
	"trcb"
	"trcb/conf"
	"trcb/logger"
)

var log = logger.WithField("Config🔁", "配置热应用")

// Runtime 把配置变更应用到真实运行时。
//
// 物模型：关闭旧采集任务 -> 构建新任务 -> 启动循环，其他模型不受影响。
// 通道：先停掉该通道上所有模型的循环 -> 关闭旧设备（真正关串口/连接）
// -> 建新设备 -> 重新拉起这些模型。
//
// 注意：ReadLoop 的 Shutdown 只是置标志位，旧循环要等当前一轮采集结束
// 才退出，所以重建期间新旧循环会有短暂重叠（与原配置热更新行为一致）。
type Runtime struct {
	// DMS 采集任务注册表（global.GVA_DMS）
	DMS trcb.DeviceModels
	// Devices 通道设备注册表（global.GVA_DS）
	Devices trcb.Devices

	// Build 构建单个采集任务，由装配层注入以避免 configsvc 反向依赖 core
	Build func(m trcb.Model) (trcb.DeviceModel, bool)
	// BuildDevice 构建单个通道设备
	BuildDevice func(id string, ch conf.Device) (trcb.Device, error)
}

var _ Applier = (*Runtime)(nil)

// Apply 重建单个模型的采集任务。
func (r *Runtime) Apply(m trcb.Model) bool {
	if r.DMS == nil || r.Build == nil {
		return false
	}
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

// ApplyChannel 重建一个通道及其上所有模型的采集任务。
func (r *Runtime) ApplyChannel(id string, ch conf.Device, models []trcb.Model) bool {
	if r.Devices == nil || r.BuildDevice == nil {
		return false
	}

	// 1. 先停掉引用该通道的所有采集循环，避免和旧设备的读写交叉
	for _, m := range models {
		r.Remove(m.ID)
	}

	// 2. 关闭旧设备（会真正关串口 / 断开连接）
	r.Devices.Remove(id)

	// 3. 按新参数建设备
	dev, err := r.BuildDevice(id, ch)
	if err != nil {
		log.Errorf("通道 %s 重建失败，该通道上的模型将停止采集: %v", id, err)
		return false
	}
	r.Devices.Add(dev)

	// 4. 重新拉起这些模型
	for _, m := range models {
		dm, ok := r.Build(m)
		if !ok || dm == nil {
			log.Errorf("通道 %s 重建后模型 %s 启动失败", id, m.ID)
			continue
		}
		go dm.ReadLoop()
		r.DMS.Add(dm)
	}
	return true
}
