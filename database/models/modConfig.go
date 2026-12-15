package models

import "gorm.io/datatypes"

// ModConfig 保存用户级模组配置的最新一份。
// 行按 username + mod_id 唯一，只保存 configuration_options；
// 启用状态仍属于房间/世界，不在这里保存。
type ModConfig struct {
	ID                   int                                `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Username             string                             `gorm:"column:username;not null;uniqueIndex:uk_mod_configs_user_mod,priority:1" json:"-"`
	ModID                int                                `gorm:"column:mod_id;not null;uniqueIndex:uk_mod_configs_user_mod,priority:2" json:"modID"`
	ConfigurationOptions datatypes.JSONType[map[string]any] `gorm:"column:configuration_options;not null;type:json" json:"configurationOptions"`
	UpdatedAt            int64                              `gorm:"column:updated_at;not null;default:0" json:"updatedAt"`
}

func (ModConfig) TableName() string {
	return "mod_configs"
}
