package config

// NorthTopics 全部主题适配规则，按方向与 ID 排序。
func (s *Store) NorthTopics() ([]NorthTopic, error) {
	var out []NorthTopic
	err := s.db.Order("direction asc, id asc").Find(&out).Error
	return out, err
}

// SaveNorthTopic 新增或更新一条规则。
func (s *Store) SaveNorthTopic(t NorthTopic) (NorthTopic, error) {
	err := s.db.Save(&t).Error
	return t, err
}

// DeleteNorthTopic 删除一条规则。
func (s *Store) DeleteNorthTopic(id uint) error {
	return s.db.Delete(&NorthTopic{}, id).Error
}
