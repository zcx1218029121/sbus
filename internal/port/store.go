package port

import "trcb/internal/domain"

// ReadingStore 是运行时取值的存储。
//
// 与原 StatusStorage 的关键差异：存的是 domain.Reading（值），
// 不再是 *Model（配置对象本体）。配置和状态从此不再共用指针。
type ReadingStore interface {
	Put(r domain.Reading)
	Get(modelID, itemID string) (domain.Reading, bool)
	// Snapshot 返回某模型当前的取值快照。
	Snapshot(modelID string) []domain.Reading
	// All 返回全部模型当前取值。
	All() []domain.Reading
}

// ItemRepo 是数据项配置的只读视图（写侧属于配置管理，另立端口）。
type ItemRepo interface {
	Items(modelID string) []domain.ItemRef
	Item(modelID, itemID string) (domain.ItemRef, bool)
}

// ConfigRepo 是物模型配置的读侧。
//
// 具体存储由 adapter 决定：迁移期可以用 TOML，迁移后换 SQLite，
// app 层代码不变。
type ConfigRepo interface {
	ItemRepo
	// ModelIDs 全部模型 id。
	ModelIDs() []string
	// FullReportModels 需要全量上送的模型。
	FullReportModels() []string
}
