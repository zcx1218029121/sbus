package model

import (
	"sync"

	"gorm.io/gorm"
)

var _ ParamModel = (*defaultParamModel)(nil)

const (
	PARAMS_REPORT_INTERVAL        = "Interval"
	PARAMS_REPORT_PARAMS_INTERVAL = "paramsInterval"
)

// ! 为避免并发问题  返回一个无效的数据
type (
	Param struct {
		ID uint `gorm:"primarykey;autoIncrement"`
		gorm.Model
		// 唯一id
		Key string `gorm:"index;size:60;not null;comment:参数唯一key"`
		// 唯一值
		Value string
	}
	ParamModel interface {
		AutoMigrate() error
		UpdateParam(param *Param) error
		GetParam(key string) (*Param, error)
		UpdateParamById(param *Param) error
		// 软删除全部的key
		DeleteParam(key string) error
		DeleteParamByID(id uint) error
		Insert(param *Param) error
		GetParams() ([]*Param, error)
		Refresh()
	}
	defaultParamModel struct {
		db *gorm.DB
		*cache
	}
)

// ! 刷新缓存 避免手动调用
func (model *defaultParamModel) Refresh() {
	model.cache.Range(func(key, value any) bool {
		model.cache.Delete(key)
		return true
	})

	var params []*Param
	err := model.db.Find(&params).Error
	if err == nil {
		for _, p := range params {
			model.cache.setParam(p)
		}
	}
}

// UpdateParamById implements ParamModel.
func (model *defaultParamModel) UpdateParamById(param *Param) error {
	model.cache.setParam(param)
	return model.db.Save(&param).Error
}

// AutoMigrate implements ParamModel.
func (model *defaultParamModel) AutoMigrate() error {
	model.cache = &cache{}
	return model.db.AutoMigrate(&Param{})
}

func NewModel(db *gorm.DB) ParamModel {
	return &defaultParamModel{
		db: db,
	}
}

// 硬删除 防止边端数据过多
func (model *defaultParamModel) DeleteParam(key string) error {
	model.cache.del(key)
	return model.db.Unscoped().Where("key=?", key).Delete(&Param{}).Error
}

// 改方法不会立刻同步到缓存 只有分支管理器执行后才会
func (model *defaultParamModel) DeleteParamByID(id uint) error {
	return model.db.Delete(&Param{ID: id}).Error
}

// GetParam from cache
func (model *defaultParamModel) GetParam(key string) (*Param, error) {
	if resp, ok := model.cache.getParam(key); ok {
		return resp, nil
	} else {
		err := model.db.Where("key=?", key).First(&resp).Error
		if err != nil {
			return nil, err
		}

		return resp, nil
	}
}

// 对params的修改必须有分支管理器线程进行管理否则可能出现 并发问题
func (model *defaultParamModel) GetParams() ([]*Param, error) {
	return model.cache.all(), nil
}

// SetParam implements ParamModel.
func (model *defaultParamModel) UpdateParam(param *Param) error {
	return model.db.Model(&Param{}).Where("key=?", param.Key).Update("value", param.Value).Error
}
func (model *defaultParamModel) Insert(param *Param) error {
	return model.db.Create(param).Error
}

// 缓存sqlite 查询结果 避免多线程访问的情况下出现 sqlite busy 的问题 可能存在脏读的可能
type cache struct {
	sync.Map
}

func (c *cache) getParam(key string) (*Param, bool) {
	if v, ok := c.Load(key); !ok {
		return nil, ok
	} else {
		return v.(*Param), ok
	}
}
func (c *cache) setParam(param *Param) {
	c.Store(param.Key, param)
}
func (c *cache) del(key string) {
	c.Delete(key)
}
func (c *cache) all() []*Param {
	var result []*Param
	c.Range(func(key, value any) bool {
		result = append(result, value.(*Param))
		return true
	})
	return result
}
