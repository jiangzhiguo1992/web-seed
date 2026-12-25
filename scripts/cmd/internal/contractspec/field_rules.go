package contractspec

// FieldAt 按连续的直接子字段名查找字段；对象子字段走 fields/item_fields，
// 避免在生成器/校验器里再写一份字段路径和类型词表。
func (s *Schema) FieldAt(path ...string) (Field, bool) {
	if s == nil || len(path) == 0 {
		return Field{}, false
	}
	current := s.Fields
	var target Field
	for _, name := range path {
		field, ok := FindField(current, name)
		if !ok {
			return Field{}, false
		}
		target = field
		current = append(append([]Field{}, field.Fields...), field.ItemFields...)
	}
	return target, true
}
