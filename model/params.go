package model

import (
	"gorm.io/gorm"
)

var _ ParamModel = (*defaultParamModel)(nil)

const (
	PARAMS_REPORT_INTERVAL        = "Interval"
	PARAMS_REPORT_PARAMS_INTERVAL = "paramsInterval"
)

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
	}
	defaultParamModel struct {
		db *gorm.DB
	}
)

// UpdateParamById implements ParamModel.
func (model *defaultParamModel) UpdateParamById(param *Param) error {
	return model.db.Save(&param).Error
}

// AutoMigrate implements ParamModel.
func (model *defaultParamModel) AutoMigrate() error {
	return model.db.AutoMigrate(&Param{})
}

func NewModel(db *gorm.DB) ParamModel {
	return &defaultParamModel{
		db: db,
	}
}

// DeleteParam implements ParamModel.
func (model *defaultParamModel) DeleteParam(key string) error {
	return model.db.Where("key=?", key).Delete(&Param{}).Error
}

// DeleteParamByID implements ParamModel.
func (model *defaultParamModel) DeleteParamByID(id uint) error {
	return model.db.Delete(&Param{ID: id}).Error
}

// GetParam implements ParamModel.
func (model *defaultParamModel) GetParam(key string) (*Param, error) {
	resp := &Param{}
	err := model.db.Where("key=?", key).First(&resp).Error
	if err != nil {
		return nil, err
	}

	return resp, nil
}
func (model *defaultParamModel) GetParams() ([]*Param, error) {
	var params []*Param
	err := model.db.Find(&params).Error
	if err != nil {
		return nil, err
	}
	return params, nil
}

// SetParam implements ParamModel.
func (model *defaultParamModel) UpdateParam(param *Param) error {
	return model.db.Model(&Param{}).Where("key=?", param.Key).Update("value", param.Value).Error
}
func (model *defaultParamModel) Insert(param *Param) error {
	return model.db.Create(param).Error
}
