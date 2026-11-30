package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"trcb"
	"trcb/conf"

	"gorm.io/gorm"
)

// schemaVersion 当前配置表结构版本。
const schemaVersion = "1"

// SeedReport 播种结果。
type SeedReport struct {
	Seeded   bool
	Channels int
	Models   int
	Points   int
	// DuplicatePoints 播种时发现的重复点位，格式 "模型ID/点位ID"。
	// 不阻断播种（保证历史配置无损迁移），但必须让运维看到。
	DuplicatePoints []string
}

// Store 物模型配置存储。数据库是唯一权威源。
type Store struct {
	db *gorm.DB
}

// New 基于已有连接创建存储。
func New(db *gorm.DB) *Store { return &Store{db: db} }

// Open 打开连接并建表。
func Open(db *gorm.DB) (*Store, error) {
	s := New(db)
	if err := s.Migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

// Migrate 建表 / 升级表结构。
func (s *Store) Migrate() error {
	return s.db.AutoMigrate(&Channel{}, &DeviceModel{}, &Point{}, &MetaKV{}, &BusConfig{}, &NorthConfig{}, &NorthTopic{}, &ReportConfig{}, &NorthChannel{})
}

// DB 暴露底层连接，供需要事务的调用方使用。
func (s *Store) DB() *gorm.DB { return s.db }

// Seeded 是否已从 TOML 播种过。
func (s *Store) Seeded() (bool, error) {
	var kv MetaKV
	err := s.db.Where("key = ?", metaSeededAt).First(&kv).Error
	if err == gorm.ErrRecordNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return kv.Value != "", nil
}

// Seed 把 config.toml 里的 [Devices] / [Model] 一次性写入数据库。
//
// 幂等：已播种过则直接返回 seeded=false。
// 既没有通道也没有模型时不做任何事，避免把空库标记为"已播种"。
func (s *Store) Seed(cfg *conf.Config) (*SeedReport, error) {
	rep := &SeedReport{}
	if cfg == nil {
		return rep, fmt.Errorf("config: 配置为空")
	}

	done, err := s.Seeded()
	if err != nil {
		return rep, err
	}
	if done {
		return rep, nil
	}

	if len(cfg.Devices) == 0 && len(cfg.Model) == 0 {
		return rep, nil
	}

	rep.DuplicatePoints = findDuplicatePoints(cfg.Model)
	rep.Channels = len(cfg.Devices)
	rep.Models = len(cfg.Model)
	for _, m := range cfg.Model {
		rep.Points += len(m.Points)
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := s.insertChannels(tx, cfg.Devices); err != nil {
			return err
		}
		if err := s.insertModels(tx, cfg.Model); err != nil {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if err := tx.Save(&MetaKV{Key: metaSeededAt, Value: now}).Error; err != nil {
			return err
		}
		return tx.Save(&MetaKV{Key: metaSchemaVersion, Value: schemaVersion}).Error
	})
	if err != nil {
		return rep, err
	}
	rep.Seeded = true
	return rep, nil
}

// findDuplicatePoints 找出同一模型内重复的点位 ID。
func findDuplicatePoints(models map[string]trcb.Model) []string {
	var out []string
	ids := sortedKeys(models)
	for _, id := range ids {
		seen := map[string]int{}
		for _, p := range models[id].Points {
			seen[p.ID]++
		}
		dups := make([]string, 0, len(seen))
		for pid, n := range seen {
			if n > 1 {
				dups = append(dups, pid)
			}
		}
		sort.Strings(dups)
		for _, pid := range dups {
			out = append(out, id+"/"+pid)
		}
	}
	return out
}

func (s *Store) insertChannels(tx *gorm.DB, devices map[string]conf.Device) error {
	if len(devices) == 0 {
		return nil
	}
	ids := sortedKeys(devices)
	rows := make([]Channel, 0, len(ids))
	for i, id := range ids {
		rows = append(rows, channelFromConf(id, devices[id], i))
	}
	return tx.Create(&rows).Error
}

func (s *Store) insertModels(tx *gorm.DB, models map[string]trcb.Model) error {
	if len(models) == 0 {
		return nil
	}
	ids := sortedKeys(models)

	defs := make([]DeviceModel, 0, len(ids))
	var points []Point
	for i, id := range ids {
		m := models[id]
		m.ID = id
		defs = append(defs, modelFromTRCB(m, i))
		points = append(points, pointsFromTRCB(id, m.Points)...)
	}

	if err := tx.Create(&defs).Error; err != nil {
		return err
	}
	return insertPoints(tx, points)
}

// Channels 读取全部通道，返回可直接交给 core.BuildDevices 的形态。
func (s *Store) Channels() (map[string]conf.Device, error) {
	var rows []Channel
	if err := s.db.Where("enabled = ?", true).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]conf.Device, len(rows))
	for _, r := range rows {
		out[r.ID] = channelToConf(r)
	}
	return out, nil
}

// Models 读取全部物模型，返回可直接交给 core.BuildDeviceModels 的形态。
//
// 点位按 Sort 升序还原，保证与配置顺序一致。
func (s *Store) Models() (map[string]trcb.Model, error) {
	var defs []DeviceModel
	if err := s.db.Where("enabled = ?", true).Find(&defs).Error; err != nil {
		return nil, err
	}
	if len(defs) == 0 {
		return map[string]trcb.Model{}, nil
	}

	ids := make([]string, 0, len(defs))
	for _, d := range defs {
		ids = append(ids, d.ID)
	}

	var rows []Point
	if err := s.db.Where("model_id IN ?", ids).Order("sort asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	byModel := make(map[string][]Point, len(defs))
	for _, r := range rows {
		byModel[r.ModelID] = append(byModel[r.ModelID], r)
	}

	out := make(map[string]trcb.Model, len(defs))
	for _, d := range defs {
		m := modelToTRCB(d)
		for _, r := range byModel[d.ID] {
			p, err := pointToTRCB(r)
			if err != nil {
				return nil, fmt.Errorf("模型 %s 点位 %s: %w", d.ID, r.PointID, err)
			}
			m.Points = append(m.Points, p)
		}
		out[d.ID] = m
	}
	return out, nil
}

// GetChannel 读取单个通道。
func (s *Store) GetChannel(id string) (conf.Device, error) {
	var row Channel
	if err := s.db.Where("id = ?", id).First(&row).Error; err != nil {
		return conf.Device{}, err
	}
	return channelToConf(row), nil
}

// SaveChannel 写入通道（已存在则覆盖）。
func (s *Store) SaveChannel(id string, dc conf.Device) error {
	if id == "" {
		return errors.New("config: 通道 ID 不能为空")
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		row := channelFromConf(id, dc, 0)
		row.Enabled = true

		var existing Channel
		err := tx.Where("id = ?", id).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return tx.Create(&row).Error
		case err != nil:
			return err
		default:
			row.CreatedAt = existing.CreatedAt
			return tx.Save(&row).Error
		}
	})
}

// DeleteChannel 删除通道。
func (s *Store) DeleteChannel(id string) error {
	return s.db.Where("id = ?", id).Delete(&Channel{}).Error
}

// ModelIDsByChannel 返回引用了该通道的模型 ID。
//
// 通道热更新时需要先停掉这些模型的采集循环，重建设备后再拉起。
func (s *Store) ModelIDsByChannel(channelID string) ([]string, error) {
	var ids []string
	// 显式排序：SQLite 不保证无 ORDER BY 的返回顺序，
	// 上层按这个顺序重建采集任务，顺序不稳会让行为不可复现。
	err := s.db.Model(&DeviceModel{}).
		Where("channel_id = ?", channelID).
		Order("id asc").
		Pluck("id", &ids).Error
	return ids, err
}

// GetModel 读取单个物模型（含点位，按 Sort 升序）。
// 不存在时返回 gorm.ErrRecordNotFound。
func (s *Store) GetModel(id string) (trcb.Model, error) {
	var def DeviceModel
	if err := s.db.Where("id = ?", id).First(&def).Error; err != nil {
		return trcb.Model{}, err
	}

	var rows []Point
	if err := s.db.Where("model_id = ?", id).Order("sort asc").Find(&rows).Error; err != nil {
		return trcb.Model{}, err
	}

	m := modelToTRCB(def)
	for _, r := range rows {
		p, err := pointToTRCB(r)
		if err != nil {
			return trcb.Model{}, fmt.Errorf("点位 %s: %w", r.PointID, err)
		}
		m.Points = append(m.Points, p)
	}
	return m, nil
}

// SaveModel 全量写入一个模型及其点位（已存在则覆盖，点位整体替换）。
//
// 单事务完成，避免"模型更新了、点位没更新"的中间态。
func (s *Store) SaveModel(m trcb.Model) error {
	if m.ID == "" {
		return errors.New("config: 模型 ID 不能为空")
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		def := modelFromTRCB(m, 0)
		def.Enabled = true

		var existing DeviceModel
		err := tx.Where("id = ?", m.ID).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if err := tx.Create(&def).Error; err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			def.CreatedAt = existing.CreatedAt // 保留创建时间
			if err := tx.Save(&def).Error; err != nil {
				return err
			}
		}

		// 点位整体替换：先删后插，保证顺序与内容完全一致
		if err := tx.Where("model_id = ?", m.ID).Delete(&Point{}).Error; err != nil {
			return err
		}
		return insertPoints(tx, pointsFromTRCB(m.ID, m.Points))
	})
}

// DeleteModel 删除模型及其点位。
func (s *Store) DeleteModel(id string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("model_id = ?", id).Delete(&Point{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&DeviceModel{}).Error
	})
}

// insertPoints 分批插入，避免 SQLite 变量上限。
func insertPoints(tx *gorm.DB, points []Point) error {
	const batch = 200
	for i := 0; i < len(points); i += batch {
		end := i + batch
		if end > len(points) {
			end = len(points)
		}
		if err := tx.Create(points[i:end]).Error; err != nil {
			return err
		}
	}
	return nil
}

// Stats 统计规模，供启动日志与诊断使用。

// Stats 统计规模，供启动日志与诊断使用。
func (s *Store) Stats() (channels, models, points int, err error) {
	var c, m, p int64
	if err = s.db.Model(&Channel{}).Count(&c).Error; err != nil {
		return
	}
	if err = s.db.Model(&DeviceModel{}).Count(&m).Error; err != nil {
		return
	}
	if err = s.db.Model(&Point{}).Count(&p).Error; err != nil {
		return
	}
	return int(c), int(m), int(p), nil
}

// ---- 映射 ----

func channelFromConf(id string, d conf.Device, sort int) Channel {
	return Channel{
		ID:       id,
		Name:     id,
		Protocol: d.P,
		Address:  d.Address,
		RtuName:  d.Rtu.Name,
		Baud:     d.Rtu.Baud,
		DataBits: int(d.Rtu.Size),
		Parity:   d.Rtu.Parity,
		StopBits: int(d.Rtu.StopBits),
		DelayMs:  d.Delay,
		TimeoutS: d.TimeOut,
		Enabled:  true,
		Sort:     sort,
	}
}

func channelToConf(r Channel) conf.Device {
	return conf.Device{
		Address: r.Address,
		P:       r.Protocol,
		Delay:   r.DelayMs,
		TimeOut: r.TimeoutS,
		Rtu: conf.Rtu{
			Name:     r.RtuName,
			Baud:     r.Baud,
			Size:     byte(r.DataBits),
			Parity:   r.Parity,
			StopBits: byte(r.StopBits),
		},
	}
}

func modelFromTRCB(m trcb.Model, sort int) DeviceModel {
	return DeviceModel{
		ID:           m.ID,
		Name:         m.Name,
		ChannelID:    m.Device,
		Meta:         marshalMeta(m.Meta),
		Interval:     m.Interval,
		EnableReport: m.EnableReport,
		Enabled:      true,
		Sort:         sort,
	}
}

func modelToTRCB(d DeviceModel) trcb.Model {
	return trcb.Model{
		ID:           d.ID,
		Name:         d.Name,
		Device:       d.ChannelID,
		Meta:         unmarshalMeta(d.Meta),
		Interval:     d.Interval,
		EnableReport: d.EnableReport,
	}
}

func pointsFromTRCB(modelID string, pts []trcb.Point) []Point {
	out := make([]Point, 0, len(pts))
	for i, p := range pts {
		out = append(out, Point{
			ModelID:  modelID,
			PointID:  p.ID,
			Symbol:   p.Symbol,
			Address:  p.Address,
			Name:     p.Name,
			Des:      p.Des,
			Type:     uint(p.Type),
			Rate:     p.Rate,
			Act:      uint8(p.Act),
			Max:      p.Max,
			Min:      p.Min,
			Step:     p.Step,
			Default:  p.Default,
			Ca:       p.Ca,
			Per:      p.Per,
			Interval: p.Interval,
			Must:     p.Must,
			Er:       p.Er,
			Meta:     marshalMeta(p.Meta),
			Sort:     i,
		})
	}
	return out
}

func pointToTRCB(r Point) (trcb.Point, error) {
	return trcb.Point{
		ID:       r.PointID,
		Symbol:   r.Symbol,
		Address:  r.Address,
		Name:     r.Name,
		Des:      r.Des,
		Type:     trcb.Type(r.Type),
		Rate:     r.Rate,
		Act:      trcb.Act(r.Act),
		Max:      r.Max,
		Min:      r.Min,
		Step:     r.Step,
		Default:  r.Default,
		Ca:       r.Ca,
		Per:      r.Per,
		Interval: r.Interval,
		Must:     r.Must,
		Er:       r.Er,
		Meta:     unmarshalMeta(r.Meta),
	}, nil
}

func marshalMeta(m map[string]string) string {
	if m == nil {
		return "null"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "null"
	}
	return string(b)
}

func unmarshalMeta(s string) map[string]string {
	if s == "" || s == "null" {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil
	}
	return m
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
