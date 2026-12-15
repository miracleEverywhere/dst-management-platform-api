package mod

import (
	"dst-management-platform-api/constant"
	"dst-management-platform-api/database/dao"
	"dst-management-platform-api/database/models"
	"dst-management-platform-api/dst"
	"dst-management-platform-api/logger"
	"dst-management-platform-api/service"
	"fmt"
	"strconv"
)

func (s *Service) getModConfigOptions(username string, modID int) (map[string]any, bool, error) {
	if s.modConfigDao == nil {
		return nil, false, fmt.Errorf("模组配置 DAO 未初始化")
	}

	config, err := s.modConfigDao.GetModConfig(username, modID)
	if err != nil {
		return nil, false, err
	}
	if config == nil {
		return nil, false, nil
	}

	options := config.ConfigurationOptions.Data()
	if options == nil {
		options = map[string]any{}
	}

	return options, true, nil
}

func (s *Service) saveModConfigOptions(username string, modID int, options map[string]any) error {
	if s.modConfigDao == nil {
		return fmt.Errorf("模组配置 DAO 未初始化")
	}
	if options == nil {
		options = map[string]any{}
	}

	return s.modConfigDao.SaveModConfig(username, modID, options)
}

func findWorldByID(worlds *[]models.World, worldID int) *models.World {
	for i := range *worlds {
		if (*worlds)[i].ID == worldID {
			return &(*worlds)[i]
		}
	}

	return nil
}

// persistModData 只更新 mod_data 字段，避免整行保存或重建世界导致世界 ID 变化。
func (s *Service) persistModData(room *models.Room, worlds *[]models.World, worldID int, allWorlds bool) error {
	if room.ModInOne {
		return s.roomDao.UpdateRoomModData(room.ID, room.ModData)
	}
	if allWorlds {
		return s.worldDao.UpdateWorldsModData(worlds)
	}

	world := findWorldByID(worlds, worldID)
	if world == nil {
		return fmt.Errorf("世界不存在: %d", worldID)
	}

	return s.worldDao.UpdateWorldModData(world.ID, world.ModData)
}

// backfillModConfigFromFile 在数据库没有该用户配置时，尝试从房间/世界的
// modoverrides 中恢复一份最新的已启用配置，避免禁用或重新启用时丢失旧数据。
func (s *Service) backfillModConfigFromFile(actor service.Actor, game *dst.Game, room *models.Room, worlds *[]models.World, worldID, modID int) service.Result {
	if modID <= 0 {
		return service.Success(nil)
	}

	_, exists, err := s.getModConfigOptions(actor.Username, modID)
	if err != nil {
		logger.Logger.Errorf("查询模组配置失败, username: %s, modID: %d, err: %v", actor.Username, modID, err)
		return service.Fail(constant.CodeModDBError)
	}
	if exists {
		return service.Success(nil)
	}

	worldIDs := make([]int, 0, len(*worlds)+1)
	if room.ModInOne {
		// ModInOne 时读取房间的 ModData，worldID 不参与定位。
		worldIDs = append(worldIDs, worldID)
	} else {
		if worldID > 0 {
			worldIDs = append(worldIDs, worldID)
		}
		for _, world := range *worlds {
			if world.ID == worldID {
				continue
			}
			worldIDs = append(worldIDs, world.ID)
		}
	}

	for _, id := range worldIDs {
		entry, found, err := game.GetModConfigEntry(id, modID)
		if err != nil {
			logger.Logger.Errorf("读取模组配置失败, modID: %d, err: %v", modID, err)
			return service.Fail(constant.CodeModConfigValuesError)
		}
		if !found || entry == nil || !entry.Enabled {
			continue
		}

		if err = s.saveModConfigOptions(actor.Username, modID, entry.ConfigurationOptions); err != nil {
			logger.Logger.Errorf("保存模组配置失败, username: %s, modID: %d, err: %v", actor.Username, modID, err)
			return service.Fail(constant.CodeModDBError)
		}
		break
	}

	return service.Success(nil)
}

// SettingModConfigStruct 模组配置结构
func (s *Service) SettingModConfigStruct(actor service.Actor, roomID, worldID, id int, fileURL string) service.Result {
	if !s.hasPermission(actor, strconv.Itoa(roomID)) {
		return service.Fail(constant.CodeModNoPermission)
	}

	room, worlds, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Errorf("获取基本信息失败, err: %v", err)
		return service.Fail(constant.CodeModDBError)
	}

	game := dst.NewGameController(room, worlds, roomSetting, actor.Lang)
	options, err := game.GetModConfigureOptions(worldID, id, fileURL == "", actor.Username)
	if err != nil {
		logger.Logger.Error("获取模组设置失败")
		return service.Result{Code: constant.CodeModConfigOptionsError, Data: options}
	}

	return service.Success(options)
}

// SettingModConfigValue 模组配置值。
// 已启用模组读取房间/世界 modData 里的生效配置；未启用时回退到用户级最新配置。
func (s *Service) SettingModConfigValue(actor service.Actor, roomID, worldID, id int, fileURL string) service.Result {
	if !s.hasPermission(actor, strconv.Itoa(roomID)) {
		return service.Fail(constant.CodeModNoPermission)
	}

	s.modWriteMutex.Lock()
	defer s.modWriteMutex.Unlock()

	room, worlds, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Errorf("获取基本信息失败, err: %v", err)
		return service.Fail(constant.CodeModDBError)
	}

	if id <= 0 {
		return service.Success(&dst.ModORConfig{ConfigurationOptions: map[string]any{}, Enabled: false})
	}

	game := dst.NewGameController(room, worlds, roomSetting, actor.Lang)
	entry, found, err := game.GetModConfigEntry(worldID, id)
	if err != nil {
		logger.Logger.Errorf("读取模组配置失败, modID: %d, err: %v", id, err)
		return service.Fail(constant.CodeModConfigValuesError)
	}

	if found && entry != nil && entry.Enabled {
		// 旧数据没有用户级配置时，按需从房间文件回填，不阻塞配置弹窗展示。
		_, exists, dbErr := s.getModConfigOptions(actor.Username, id)
		if dbErr != nil {
			logger.Logger.Warnf("查询模组配置失败, username: %s, modID: %d, err: %v", actor.Username, id, dbErr)
		} else if !exists {
			if saveErr := s.saveModConfigOptions(actor.Username, id, entry.ConfigurationOptions); saveErr != nil {
				logger.Logger.Warnf("回填模组配置失败, username: %s, modID: %d, err: %v", actor.Username, id, saveErr)
			}
		}

		return service.Success(entry)
	}

	options, exists, dbErr := s.getModConfigOptions(actor.Username, id)
	if dbErr != nil {
		logger.Logger.Errorf("查询模组配置失败, username: %s, modID: %d, err: %v", actor.Username, id, dbErr)
		return service.Fail(constant.CodeModDBError)
	}
	if exists {
		return service.Success(&dst.ModORConfig{ConfigurationOptions: options, Enabled: false})
	}

	return service.Success(&dst.ModORConfig{ConfigurationOptions: map[string]any{}, Enabled: false})
}

// SettingModConfigValuePut 修改模组配置值
func (s *Service) SettingModConfigValuePut(actor service.Actor, roomID, worldID, id int, fileURL string, modORConfig dst.ModORConfig) service.Result {
	if !s.hasPermission(actor, strconv.Itoa(roomID)) {
		return service.Fail(constant.CodeModNoPermission)
	}
	if id <= 0 {
		return service.Fail(constant.CodeModBadRequest)
	}

	s.modWriteMutex.Lock()
	defer s.modWriteMutex.Unlock()

	room, worlds, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Errorf("获取基本信息失败, err: %v", err)
		return service.Fail(constant.CodeModDBError)
	}

	game := dst.NewGameController(room, worlds, roomSetting, actor.Lang)
	merged, err := game.MergeModConfigOptions(worldID, id, fileURL == "", actor.Username, modORConfig.ConfigurationOptions)
	if err != nil {
		logger.Logger.Errorf("合并模组配置失败, modID: %d, err: %v", id, err)
		return service.Fail(constant.CodeModModifyConfigError)
	}

	entry, found, err := game.GetModConfigEntry(worldID, id)
	if err != nil {
		logger.Logger.Errorf("读取模组配置失败, modID: %d, err: %v", id, err)
		return service.Fail(constant.CodeModConfigValuesError)
	}

	if found && entry != nil && entry.Enabled {
		changed, changeErr := game.ModConfigureOptionsValuesChange(worldID, id, &dst.ModORConfig{
			ConfigurationOptions: merged,
			Enabled:              true,
		})
		if changeErr != nil {
			logger.Logger.Errorf("修改模组配置失败, modID: %d, err: %v", id, changeErr)
			return service.Fail(constant.CodeModModifyConfigError)
		}
		if changed {
			if err = s.persistModData(room, worlds, worldID, false); err != nil {
				logger.Logger.Errorf("更新模组配置失败, roomID: %d, err: %v", roomID, err)
				return service.Fail(constant.CodeModDBError)
			}
		}
	}

	if err = s.saveModConfigOptions(actor.Username, id, merged); err != nil {
		logger.Logger.Errorf("保存模组配置失败, username: %s, modID: %d, err: %v", actor.Username, id, err)
		return service.Fail(constant.CodeModDBError)
	}

	return service.Msg("modify mod configuration values success", nil)
}

// AddEnable 启用模组
func (s *Service) AddEnable(actor service.Actor, roomID, worldID, id int, fileURL string) service.Result {
	if !s.hasPermission(actor, strconv.Itoa(roomID)) {
		return service.Fail(constant.CodeModNoPermission)
	}

	s.modWriteMutex.Lock()
	defer s.modWriteMutex.Unlock()

	room, worlds, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Errorf("获取基本信息失败, err: %v", err)
		return service.Fail(constant.CodeModDBError)
	}

	game := dst.NewGameController(room, worlds, roomSetting, actor.Lang)
	if id > 0 {
		if err = game.EnsureModAvailable(actor.Username, id, fileURL == ""); err != nil {
			logger.Logger.Errorf("从用户缓存恢复模组失败, username: %s, modID: %d, err: %v", actor.Username, id, err)
			return service.Fail(constant.CodeModEnableFail)
		}
	}

	options := map[string]any{}
	if id > 0 {
		if result := s.backfillModConfigFromFile(actor, game, room, worlds, worldID, id); result.Code != 200 {
			return result
		}

		stored, exists, dbErr := s.getModConfigOptions(actor.Username, id)
		if dbErr != nil {
			logger.Logger.Errorf("查询模组配置失败, username: %s, modID: %d, err: %v", actor.Username, id, dbErr)
			return service.Fail(constant.CodeModDBError)
		}
		if !exists {
			stored = nil
		}

		merged, mergeErr := game.MergeModConfigOptions(worldID, id, fileURL == "", actor.Username, stored)
		if mergeErr != nil {
			logger.Logger.Errorf("获取模组默认配置失败, modID: %d, err: %v", id, mergeErr)
			return service.Fail(constant.CodeModEnableFail)
		}
		if err = s.saveModConfigOptions(actor.Username, id, merged); err != nil {
			logger.Logger.Errorf("保存模组配置失败, username: %s, modID: %d, err: %v", actor.Username, id, err)
			return service.Fail(constant.CodeModDBError)
		}

		options = merged
	}

	if err = game.ModEnableWithConfig(id, options); err != nil {
		logger.Logger.Errorf("模组启用失败, err: %v", err)
		return service.Fail(constant.CodeModEnableFail)
	}

	if err = s.persistModData(room, worlds, worldID, true); err != nil {
		logger.Logger.Errorf("更新模组配置失败, roomID: %d, err: %v", roomID, err)
		return service.Fail(constant.CodeModDBError)
	}

	// 启用本身不受全局屏蔽影响：banned_mods.txt 由游戏引擎在加载时过滤。
	// 这里只在启用成功后额外提示，避免面板显示「已启用」而用户不知道模组不会被加载。
	if s.isModBanned(id) {
		return service.Msg("mod enable success but globally banned", nil)
	}

	return service.Msg("mod enable success", nil)
}

// AddDisable 禁用模组
func (s *Service) AddDisable(actor service.Actor, roomID, worldID, id int) service.Result {
	if !s.hasPermission(actor, strconv.Itoa(roomID)) {
		return service.Fail(constant.CodeModNoPermission)
	}

	s.modWriteMutex.Lock()
	defer s.modWriteMutex.Unlock()

	room, worlds, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Errorf("获取基本信息失败, err: %v", err)
		return service.Fail(constant.CodeModDBError)
	}

	game := dst.NewGameController(room, worlds, roomSetting, actor.Lang)
	if result := s.backfillModConfigFromFile(actor, game, room, worlds, worldID, id); result.Code != 200 {
		return result
	}

	err = game.ModDisable(id)
	if err != nil {
		logger.Logger.Errorf("模组禁用失败, err: %v", err)
		return service.Fail(constant.CodeModDisableFail)
	}

	if err = s.persistModData(room, worlds, worldID, true); err != nil {
		logger.Logger.Errorf("更新模组配置失败, roomID: %d, err: %v", roomID, err)
		return service.Fail(constant.CodeModDBError)
	}

	return service.Msg("mod disable success", nil)
}

// EnabledMods 已启用模组列表
func (s *Service) EnabledMods(actor service.Actor, roomID, worldID int) service.Result {
	if !s.hasPermission(actor, strconv.Itoa(roomID)) {
		return service.Fail(constant.CodeModNoPermission)
	}

	room, worlds, roomSetting, err := dao.FetchGameInfo(roomID)
	if err != nil {
		logger.Logger.Errorf("获取基本信息失败, err: %v", err)
		return service.Fail(constant.CodeModDBError)
	}

	game := dst.NewGameController(room, worlds, roomSetting, actor.Lang)
	modsID, err := game.GetEnabledMods(worldID)
	if err != nil {
		logger.Logger.Error("获取模组设置失败")
		return service.Result{Code: constant.CodeModGetEnabledFail, Data: modsID}
	}

	if err = s.addDownloadedModInfo(&modsID, actor.Lang); err != nil {
		logger.Logger.Error("添加模组额外信息失败")
	}

	return service.Success(modsID)
}

// ModInfo 批量查询模组信息
func (s *Service) ModInfo(actor service.Actor, inputIDs []int) service.Result {
	modIDs := make([]int, 0, len(inputIDs))
	seen := make(map[int]struct{}, len(inputIDs))
	for _, modID := range inputIDs {
		if modID <= 0 {
			continue
		}
		if _, ok := seen[modID]; ok {
			continue
		}

		seen[modID] = struct{}{}
		modIDs = append(modIDs, modID)
	}

	mods := make([]dst.DownloadedMod, 0, len(modIDs))
	for _, modID := range modIDs {
		mods = append(mods, dst.DownloadedMod{ID: modID})
	}

	if len(mods) > 0 {
		err := s.addDownloadedModInfo(&mods, actor.Lang)
		if err != nil {
			logger.Logger.Errorf("获取模组信息失败, err: %v", err)
			return service.Fail(constant.CodeModSearchFail)
		}
	}

	return service.Success(mods)
}
