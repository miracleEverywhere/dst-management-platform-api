package db

import (
	"dst-management-platform-api/database/models"
	"dst-management-platform-api/logger"
	"fmt"
	"os"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	dbLogger "gorm.io/gorm/logger"
)

var DB *gorm.DB

func InitDB(dbPath string) {
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		err = os.MkdirAll(dbPath, os.ModePerm)
		if err != nil {
			panic("无法创建日志目录: " + err.Error())
		}
	}

	var err error
	dsn := fmt.Sprintf("%s/dmp.db?cache=shared&_pragma=busy_timeout(5000)", dbPath)
	logger.Logger.Debug(fmt.Sprintf("数据库连接为%s", dsn))

	DB, err = gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: dbLogger.Default.LogMode(dbLogger.Silent),
	})
	if err != nil {
		logger.Logger.Errorf("数据库连接失败, err: %v", err)
		panic(fmt.Sprintf("数据库连接失败: %s", err.Error()))
	}

	// SQLite 内存优化：WAL模式减少内存、NORMAL同步减I/O、限制页缓存、禁用mmap
	if rawDB, _ := DB.DB(); rawDB != nil {
		rawDB.SetMaxOpenConns(1)
		rawDB.SetMaxIdleConns(1)
	}
	DB.Exec("PRAGMA journal_mode=WAL")
	DB.Exec("PRAGMA synchronous=NORMAL")
	DB.Exec("PRAGMA cache_size=-512")
	DB.Exec("PRAGMA mmap_size=0")

	logger.Logger.Info("数据库连接成功")
}

var AllTables = []any{
	&models.User{},
	&models.System{},
	&models.Room{},
	&models.World{},
	&models.RoomSetting{},
	&models.GlobalSetting{},
	&models.UidMap{},
	&models.Plugin{},
	&models.DstImage{},
	&models.RoomAISetting{},
	&models.ModInfo{},
	&models.ModConfig{},
	&models.BannedMod{},
	&models.MapImage{},
	&models.Favorite{},
	&models.CloudLink{},
	&models.CloudFavoriteMap{},
	&models.DiagnosisRecord{},
	&models.DiagnosisActionRecord{},
}

func AutoMigrate() {
	logger.Logger.Debug("正在检查数据库表结构")
	err := DB.AutoMigrate(AllTables...)
	if err != nil {
		logger.Logger.Errorf("数据库表结构检查失败, err: %v", err)
		panic(fmt.Sprintf("数据库表结构检查失败: %s", err.Error()))
	}
	logger.Logger.Debug("数据库表结构检查完成")
}
