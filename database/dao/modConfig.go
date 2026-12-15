package dao

import (
	"dst-management-platform-api/database/models"
	"errors"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ModConfigDAO struct {
	BaseDAO[models.ModConfig]
}

func NewModConfigDAO(db *gorm.DB) *ModConfigDAO {
	return &ModConfigDAO{
		BaseDAO: *NewBaseDAO[models.ModConfig](db),
	}
}

// GetModConfig 读取用户对指定模组的最新配置，不存在时返回 nil。
func (d *ModConfigDAO) GetModConfig(username string, modID int) (*models.ModConfig, error) {
	if username == "" || modID <= 0 {
		return nil, nil
	}

	var config models.ModConfig
	err := d.db.Where("username = ? AND mod_id = ?", username, modID).First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &config, nil
}

// SaveModConfig 写入或覆盖用户对指定模组的最新配置。
func (d *ModConfigDAO) SaveModConfig(username string, modID int, options map[string]any) error {
	if username == "" || modID <= 0 {
		return gorm.ErrInvalidData
	}
	if options == nil {
		options = map[string]any{}
	}

	config := models.ModConfig{
		Username:             username,
		ModID:                modID,
		ConfigurationOptions: datatypes.NewJSONType(options),
		UpdatedAt:            time.Now().UnixMilli(),
	}

	return d.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "username"}, {Name: "mod_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"configuration_options", "updated_at"}),
	}).Create(&config).Error
}

// DeleteByUsername 删除用户保存的全部模组配置。
func (d *ModConfigDAO) DeleteByUsername(username string) error {
	if username == "" {
		return gorm.ErrInvalidData
	}

	return d.db.Where("username = ?", username).Delete(&models.ModConfig{}).Error
}
