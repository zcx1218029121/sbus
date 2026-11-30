package config

// NorthChannels 全部通道，按 ID 排序。
func (s *Store) NorthChannels() ([]NorthChannel, error) {
	var out []NorthChannel
	err := s.db.Order("id asc").Find(&out).Error
	return out, err
}

// SaveNorthChannel 新增或更新一条通道。
func (s *Store) SaveNorthChannel(c NorthChannel) (NorthChannel, error) {
	if c.ID == 0 {
		var n int64
		if err := s.db.Model(&NorthChannel{}).Where("name = ?", c.Name).Count(&n).Error; err != nil {
			return c, err
		}
		if n > 0 {
			// 同名视为更新，避免唯一索引冲突
			if err := s.db.Where("name = ?", c.Name).First(&c).Error; err != nil {
				return c, err
			}
		}
	}
	err := s.db.Save(&c).Error
	return c, err
}

// DeleteNorthChannel 删除通道，并连带删除它的规则。
func (s *Store) DeleteNorthChannel(id uint) error {
	var c NorthChannel
	if err := s.db.First(&c, id).Error; err != nil {
		return err
	}
	if err := s.db.Where("channel = ?", c.Name).Delete(&NorthTopic{}).Error; err != nil {
		return err
	}
	return s.db.Delete(&NorthChannel{}, id).Error
}
