package dst

import (
	"context"
	"dst-management-platform-api/database/models"
)

// SaveAll 保存所有配置文件
func (g *Game) SaveAll() error {
	var err error

	// cluster
	err = g.createRoom()
	if err != nil {
		return err
	}

	// worlds
	err = g.createWorlds()
	if err != nil {
		return err
	}

	return nil
}

// StartWorld 启动一个世界
func (g *Game) StartWorld(id int) error {
	return g.startWorld(id)
}

// StartAllWorld 启动所有世界
func (g *Game) StartAllWorld() error {
	return g.startAllWorld()
}

// StopWorld 关闭一个世界
func (g *Game) StopWorld(id int) error {
	return g.stopWorld(id)
}

// StopAllWorld 关闭所有世界
func (g *Game) StopAllWorld() error {
	return g.stopAllWorld()
}

func (g *Game) WorldUpStatus(id int) bool {
	return g.worldUpStatus(id)
}

func (g *Game) WorldPerformanceStatus(id int) PerformanceStatus {
	return g.worldPerformanceStatus(id)
}

// DeleteWorld 删除指定世界
func (g *Game) DeleteWorld(id int) error {
	return g.deleteWorld(id)
}

// Reset 重置世界，force：关闭世界--删除世界--启动世界
func (g *Game) Reset(force bool) error {
	return g.reset(force)
}

// Announce 宣告，会循环所有世界，直到执行成功
func (g *Game) Announce(message string) error {
	return g.announce(message)
}

func (g *Game) SystemMsg(message string) error {
	return g.systemMsg(message)
}

// ConsoleCmd 指定世界执行命令
func (g *Game) ConsoleCmd(cmd string, worldID int) error {
	return g.consoleCmd(cmd, worldID)
}

// SessionInfo 获取存档信息
func (g *Game) SessionInfo() *RoomSessionInfo {
	return g.sessionInfo()
}

// DownloadMod 下载模组
func (g *Game) DownloadMod(id int, fileURL string) (error, int64) {
	return g.downloadMod(id, fileURL)
}

// GetDownloadedMods 获取已经下载的模组，包含当前用户缓存中的模组
func (g *Game) GetDownloadedMods(username string) *[]DownloadedMod {
	return g.getDownloadedMods(username)
}

// SaveModToUserCache 将下载成功的模组保存一份到当前用户缓存
func (g *Game) SaveModToUserCache(username string, id int, ugc bool) error {
	return g.saveModToUserCache(username, id, ugc)
}

// EnsureModAvailable 房间缺少模组时从当前用户缓存恢复
func (g *Game) EnsureModAvailable(username string, id int, ugc bool) error {
	return g.ensureModAvailable(username, id, ugc)
}

// DeleteUserCachedMod 删除当前用户缓存中的指定模组（ugc 与 not_ugc 副本）
func (g *Game) DeleteUserCachedMod(username string, id int) error {
	return g.deleteUserCachedMod(username, id)
}

// GetModConfigureOptions 返回动态表单结构；模组只在用户缓存时回退读取用户缓存。
func (g *Game) GetModConfigureOptions(worldID, modID int, ugc bool, username string) (*[]ConfigurationOption, error) {
	return g.getModConfigureOptions(worldID, modID, ugc, username)
}

// GetModDefaultConfig 返回模组在 modinfo.lua 中声明的默认配置
func (g *Game) GetModDefaultConfig(worldID, modID int, ugc bool, username string) (map[string]any, error) {
	return g.getModDefaultConfig(worldID, modID, ugc, username)
}

// MergeModConfigOptions 按当前 modinfo.lua 合并模组配置
func (g *Game) MergeModConfigOptions(worldID, modID int, ugc bool, username string, configurationOptions map[string]any) (map[string]any, error) {
	return g.mergeModConfigOptions(worldID, modID, ugc, username, configurationOptions)
}

// GetModConfigEntry 读取当前目标中某模组的 modoverrides 条目
func (g *Game) GetModConfigEntry(worldID, modID int) (*ModORConfig, bool, error) {
	return g.getModConfigEntry(worldID, modID)
}

// ModConfigureOptionsValuesChange 修改已启用模组的配置，返回是否实际写入了文件
func (g *Game) ModConfigureOptionsValuesChange(worldID, modID int, modConfig *ModORConfig) (bool, error) {
	return g.modConfigureOptionsValuesChange(worldID, modID, modConfig)
}

// ModEnable 启用mod，保存文件，返回给handler函数保存到数据库
func (g *Game) ModEnable(worldID, modID int, ugc bool) error {
	return g.modEnable(worldID, modID, ugc)
}

// ModEnableWithConfig 使用给定配置启用模组，已启用的世界保留各自配置
func (g *Game) ModEnableWithConfig(modID int, configurationOptions map[string]any) error {
	return g.modEnableWithConfig(modID, configurationOptions)
}

// GetEnabledMods 获取启用的mod列表
func (g *Game) GetEnabledMods(worldID int) ([]DownloadedMod, error) {
	return g.getEnabledMods(worldID)
}

// ModDisable 禁用mod，保存文件，返回给handler函数保存到数据库
func (g *Game) ModDisable(modID int) error {
	return g.modDisable(modID)
}

// ModDelete 删除模组
func (g *Game) ModDelete(modID int, fileURL string) error {
	return g.deleteMod(modID, fileURL)
}

// LogContent 获取日志
func (g *Game) LogContent(logType string, id, lines int) []string {
	return g.getLogContent(logType, id, lines)
}

// HistoryFileList 获取历史日志文件列表
func (g *Game) HistoryFileList(logType string, id int) []string {
	return g.historyFileList(logType, id)
}

// HistoryFileContent 获取历史日志文件内容
func (g *Game) HistoryFileContent(logType, logfileName string, id int) string {
	return g.historyFileContent(logType, logfileName, id)
}

// LogsInfo 获取日志大小
func (g *Game) LogsInfo() LogInfo {
	return g.logsInfo()
}

// LogsClean 删除日志
func (g *Game) LogsClean(cleanLogs *CleanLogs) bool {
	return g.logsClean(cleanLogs)
}

// LogsList 获取日志文件列表
func (g *Game) LogsList(admin bool) []string {
	return g.logsList(admin)
}

// GetOnlinePlayerList 获取玩家列表
func (g *Game) GetOnlinePlayerList(id int) ([]string, error) {
	return g.getOnlinePlayerList(id)
}

// GetLastAliveTime 获取指定世界最后的存活时间
func (g *Game) GetLastAliveTime(id int) (string, error) {
	return g.getLastAliveTime(id)
}

// Backup 创建备份文件
func (g *Game) Backup() error {
	return g.backup()
}

// Restore 恢复备份
func (g *Game) Restore(filename string) (*SaveJson, error) {
	return g.restore(filename)
}

// GetBackups 获取备份文件
func (g *Game) GetBackups() ([]BackupFile, error) {
	return g.getBackups()
}

// DeleteBackups 批量删除备份文件，返回删除的个数
func (g *Game) DeleteBackups(filenames []string) int {
	return g.deleteBackups(filenames)
}

// RunningScreens 获取正在运行的screen
func (g *Game) RunningScreens() ([]string, error) {
	return g.runningScreen()
}

// DeleteRoom 删除房间相关文件
func (g *Game) DeleteRoom() error {
	return g.deleteRoom()
}

// AddPlayerList 三个名单添加uid
func (g *Game) AddPlayerList(uids []string, listType string) error {
	return g.addPlayerList(uids, listType)
}

// RemovePlayerList 三个名单删除uid
func (g *Game) RemovePlayerList(uid, listType string) error {
	return g.removePlayerList(uid, listType)
}

// RemovePlayerListAll 清空三个名单
func (g *Game) RemovePlayerListAll(listType string) error {
	return g.removePlayerListAll(listType)
}

// GetPlayerList 获取三个名单
func (g *Game) GetPlayerList(listType string) []string {
	switch listType {
	case "adminlist":
		//logger.Logger.Debug(utils.StructToFlatString(g.adminlist))
		return g.adminlist
	case "blocklist":
		return g.blocklist
	case "whitelist":
		return g.whitelist
	default:
		return []string{}
	}
}

// GetSnapshot 获取饥荒存档文件
func (g *Game) GetSnapshot() ([]SnapshotFile, error) {
	return g.getSnapshot()
}

// DeleteSnapshot 删除饥荒存档文件，所有世界
func (g *Game) DeleteSnapshot(filename string) error {
	return g.deleteSnapshot(filename)
}

// DeleteAcf 删除acf文件
func (g *Game) DeleteAcf() error {
	return g.deleteAcf()
}

// ChatMessages 玩家聊天列表
func (g *Game) ChatMessages(lines int, needTime bool) ([]ChatMessage, error) {
	return g.chatMessages(lines, needTime)
}

// TmiConsoleCmd Tmi插件执行命令
func (g *Game) TmiConsoleCmd(t, uid, prefab string, num, worldID int) error {
	return g.tmiConsoleCmd(t, uid, prefab, num, worldID)
}

// TailChatLog 先输出聊天日志的最后 lines 行，之后持续输出新写入的完整行。
// 监听的是日志所在目录，游戏重启导致日志被截断、删除或替换后会自动重新打开文件。
// 调用方应在不再需要日志时取消 ctx，并持续消费 output，避免阻塞日志读取。
func (g *Game) TailChatLog(ctx context.Context, lines int, output chan<- string) error {
	return g.tailChatLog(ctx, lines, output)
}

// RoomID 返回房间 ID
func (g *Game) RoomID() int {
	return g.room.ID
}

// Worlds 返回世界信息
func (g *Game) Worlds() []models.World {
	original := *g.worlds
	copySlice := make([]models.World, len(original))
	copy(copySlice, original)
	return copySlice
}
