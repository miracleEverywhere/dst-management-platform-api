package dst

import (
	"dst-management-platform-api/cache"
	"dst-management-platform-api/constant"
	"dst-management-platform-api/logger"
	"dst-management-platform-api/utils"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuin/gopher-lua"
)

var modAcfMutex sync.Mutex

type modSaveData struct {
	ugcPath    string
	notUgcPath string
}

func (g *Game) dsModsSetup() error {
	g.roomMutex.Lock()
	defer g.roomMutex.Unlock()

	var modData string
	if g.room.ModInOne {
		modData = g.room.ModData
	} else {
		modData = g.worldSaveData[0].ModData
	}

	L := utils.NewSafeLuaState()
	defer L.Close()
	if err := L.DoString(modData); err != nil {
		logger.Logger.Warnf("解析模组配置失败，可能含有lua注入，终止：%v", err)
		return fmt.Errorf("解析模组配置失败，可能含有lua注入，终止：%v", err)
	}
	modsTable := L.Get(-1)
	fileContent := ""
	if tbl, ok := modsTable.(*lua.LTable); ok {
		// 有配置，但为空
		if tbl.Len() == 0 {
			err := utils.TruncAndWriteFile(getGameModSettingPath(), fileContent)
			if err != nil {
				return err
			}
		}
		tbl.ForEach(func(key lua.LValue, value lua.LValue) {
			// 检查键是否是字符串，并且以 "workshop-" 开头
			if strKey, ok := key.(lua.LString); ok && strings.HasPrefix(string(strKey), "workshop-") {
				// 提取 "workshop-" 后面的数字
				workshopID := strings.TrimPrefix(string(strKey), "workshop-")
				fileContent = fileContent + "ServerModSetup(\"" + workshopID + "\")\n"
			}
		})
		// 有配置，不为空
		err := utils.TruncAndWriteFile(getGameModSettingPath(), fileContent)
		if err != nil {
			return err
		}
	} else {
		// 无配置
		err := utils.TruncAndWriteFile(getGameModSettingPath(), fileContent)
		if err != nil {
			return err
		}
	}

	return nil
}

func getGameModSettingPath() string {
	if cache.OsType == constant.Darwin {
		return constant.DarwinGameModSettingPath
	} else {
		return constant.GameModSettingPath
	}
}

func (g *Game) downloadMod(id int, fileURL string) (error, int64) {
	ugc := fileURL == ""

	atomic.AddInt32(&cache.ModDownloadExecuting, 1)
	defer atomic.AddInt32(&cache.ModDownloadExecuting, -1)
	modAcfMutex.Lock()
	defer modAcfMutex.Unlock()
	stopMonitor := g.monitorModDownload(id, ugc)
	defer stopMonitor()

	var (
		err     error
		modSize int64
	)

	if ugc {
		// 1. ugc mod 统一下载到 dmp_files/ugc, 也就是dmp_files/ugc/{cluster}/steamapps/workshop{appworkshop_322330.acf  content  downloads}
		// 2. 下载完成后，将下载的mod文件全部移动至{ugcPath}/{cluster}/{worlds}/ 删除-复制
		// 3. 读取游戏acf文件和dmp_files的acf文件，更新当前mod-id所对应的所有字段

		// 1
		logger.Logger.Debugf("正在下载模组：%d", id)
		downloadCmd := g.generateModDownloadCmd(id)
		logger.Logger.Debug(downloadCmd)
		err = utils.BashCMD(downloadCmd)
		if err != nil {
			logger.Logger.Errorf("下载模组失败, err: %v", err)
			return err, modSize
		}
		time.Sleep(500 * time.Millisecond)

		// 2
		logger.Logger.Debugf("正在移动模组：%d", id)
		err = g.removeGameOldMod(id)
		if err != nil {
			logger.Logger.Errorf("移动模组失败, err: %v", err)
			return err, modSize
		}
		copyCmd := g.generateModCopyCmd(id)
		logger.Logger.Debug(copyCmd)
		err = utils.BashCMD(copyCmd)
		if err != nil {
			logger.Logger.Errorf("移动模组失败, err: %v", err)
			return err, modSize
		}
		time.Sleep(500 * time.Millisecond)

		// 3
		gameAcfPath := fmt.Sprintf("%s/%s/appworkshop_322330.acf", g.ugcPath, g.worldSaveData[0].WorldName)
		logger.Logger.Debugf("正在处理acf文件：%s", gameAcfPath)
		gameAcfContent, err := utils.ReadLinesToSlice(gameAcfPath)
		if err != nil {
			gameAcfContent = []string{}
		}
		err = g.processAcf(id)
		if err != nil {
			logger.Logger.Errorf("修改acf文件失败, err: %v", err)
			// 下载失败就恢复下载前的acf文件
			logger.Logger.Info("正在恢复旧的acf文件")
			for _, world := range g.worldSaveData {
				gameAcfPath = fmt.Sprintf("%s/%s/appworkshop_322330.acf", g.ugcPath, world.WorldName)
				writeErr := utils.WriteLinesFromSlice(gameAcfPath, gameAcfContent)
				if writeErr != nil {
					logger.Logger.Errorf("恢复acf文件失败, err: %v", writeErr)
				}
			}

			return err, modSize
		}
		time.Sleep(500 * time.Millisecond)

		modSize, err = utils.GetDirSize(fmt.Sprintf("%s/%s/content/322330/%d", g.ugcPath, g.worldSaveData[0].WorldName, id))
		logger.Logger.Debugf("模组路径为%s", fmt.Sprintf("%s/%s/content/322330/%d", g.ugcPath, g.worldSaveData[0].WorldName, id))
		logger.Logger.Debugf("模组大小为%d", modSize)
		if err != nil {
			logger.Logger.Errorf("获取模组大小失败, err: %v", err)
			return err, modSize
		}

	} else {
		// 1. 下载zip文件并保存
		// 2. 解压zip文件至{g.notUgcPath}/workshop-id
		err, modSize = downloadNotUGCMod(fileURL, id, g.notUgcPath)
		if err != nil {
			logger.Logger.Errorf("下载mod失败, err: %v", err)
			return err, modSize
		}
	}

	return nil, modSize
}

func (g *Game) generateModDownloadCmd(id int) string {
	return fmt.Sprintf("steamcmd/steamcmd.sh +force_install_dir %s/%s/mods/ugc/%s +login anonymous +workshop_download_item 322330 %d +quit", cache.CurrentDir, constant.DmpFiles, g.clusterName, id)
}

// ugcDownloadBytes 返回 SteamCMD 下载目录中模组当前占用的字节数。
func (g *Game) ugcDownloadBytes(id int) int64 {
	paths := []string{
		fmt.Sprintf("%s/mods/ugc/%s/steamapps/workshop/downloads/322330/%d", constant.DmpFiles, g.clusterName, id),
		fmt.Sprintf("%s/mods/ugc/%s/steamapps/workshop/temp/322330/%d", constant.DmpFiles, g.clusterName, id),
	}
	var largest int64
	for _, path := range paths {
		size, err := utils.GetDirSize(path)
		if err == nil && size > largest {
			largest = size
		}
	}
	return largest
}

func (g *Game) monitorModDownload(id int, ugc bool) func() {
	if cache.ModDownloadStatus == nil {
		return func() {}
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				g.updateModDownloadStatus(id, ugc)
			case <-stop:
				return
			}
		}
	}()

	return func() {
		close(stop)
		<-done
	}
}

func (g *Game) updateModDownloadStatus(id int, ugc bool) {
	item, err := cache.ModDownloadStatus.Get(g.room.ID, id)
	if err != nil {
		return
	}

	var currentSize int64
	if ugc {
		currentSize = g.ugcDownloadBytes(id)
	} else {
		currentSize, err = utils.GetFileSize(fmt.Sprintf("%s/%d.zip", g.notUgcPath, id))
		if err != nil {
			currentSize = 0
		}
	}

	_ = cache.ModDownloadStatus.Set(g.room.ID, &cache.ModItem{
		ID:          id,
		Size:        item.Size,
		CurrentSize: modDownloadSizeToInt(currentSize),
	})
}

func modDownloadSizeToInt(size int64) int {
	if size <= 0 {
		return 0
	}
	maxInt := int64(^uint(0) >> 1)
	if size > maxInt {
		return int(maxInt)
	}
	return int(size)
}

func (g *Game) removeGameOldMod(id int) error {
	for _, world := range g.worldSaveData {
		path := fmt.Sprintf("%s/%s/content/322330/%d", g.ugcPath, world.WorldName, id)
		err := utils.RemoveDir(path)
		if err != nil {
			return err
		}
	}
	return nil
}

func (g *Game) generateModCopyCmd(id int) string {
	if len(g.worldSaveData) == 0 {
		return ""
	}

	dmpPath := fmt.Sprintf("%s/mods/ugc/%s/steamapps/workshop/content/322330/%d", constant.DmpFiles, g.clusterName, id)

	var cmds []string

	// 生成 复制 命令，world.WorldName来自数据库或存档，使用ShellQuote避免被bash解释
	for _, world := range g.worldSaveData {
		gamePath := fmt.Sprintf("%s/%s/content/322330/%d", g.ugcPath, world.WorldName, id)
		cmd := fmt.Sprintf("mkdir -p %s", utils.ShellQuote(fmt.Sprintf("%s/%s/content/322330", g.ugcPath, world.WorldName)))
		cmds = append(cmds, cmd)
		cmd = fmt.Sprintf("cp -r %s %s", utils.ShellQuote(dmpPath), utils.ShellQuote(gamePath))
		cmds = append(cmds, cmd)
	}

	return strings.Join(cmds, " && ")
}

func (g *Game) processAcf(id int) error {
	acfModID := strconv.Itoa(id)

	dmpAcfPath := fmt.Sprintf("%s/mods/ugc/%s/steamapps/workshop/appworkshop_322330.acf", constant.DmpFiles, g.clusterName)
	gameAcfPath := fmt.Sprintf("%s/%s/appworkshop_322330.acf", g.ugcPath, g.worldSaveData[0].WorldName)

	err := utils.EnsureFileExists(gameAcfPath)
	if err != nil {
		logger.Logger.Errorf("EnsureFileExists失败, path: %v", gameAcfPath)
		return err
	}

	dmpAcfParser, err := utils.NewParser(dmpAcfPath)
	if err != nil {
		return err
	}

	gameAcfContent, err := os.ReadFile(gameAcfPath)
	if err != nil {
		return err
	}

	var writtenContent string

	if len(gameAcfContent) == 0 {
		// 如果游戏mod目录没有acf文件，直接使用dmp下载的acf文件
		writtenContent = strings.Join(dmpAcfParser.Format(), "\n")
	} else {
		// 如果游戏mod目录含有acf文件，处理游戏acf文件
		gameAcfParser, err := utils.NewParser(gameAcfPath)
		if err != nil {
			return err
		}

		newMod, err := dmpAcfParser.GetWorkshopItemsInstalled(acfModID)
		if err != nil {
			return err
		}

		err = gameAcfParser.AddWorkshopItemsInstalled(newMod)
		if err != nil {
			return err
		}

		writtenContent = strings.Join(gameAcfParser.Format(), "\n")
	}

	for _, world := range g.worldSaveData {
		gameAcfPath = fmt.Sprintf("%s/%s/appworkshop_322330.acf", g.ugcPath, world.WorldName)
		err = utils.EnsureDirExists(fmt.Sprintf("%s/%s", g.ugcPath, world.WorldName))
		if err != nil {
			return err
		}
		err = utils.TruncAndWriteFile(gameAcfPath, writtenContent)
		if err != nil {
			return err
		}
	}

	return nil
}

type DownloadedMod struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	LocalSize  string `json:"localSize"`
	ServerSize string `json:"serverSize"`
	FileURL    string `json:"file_url"`
	PreviewURL string `json:"preview_url"`
}

func (g *Game) getDownloadedMods(username string) *[]DownloadedMod {
	var downloadedMods []DownloadedMod

	// 获取非ugc
	modDirs, err := utils.GetDirs(g.notUgcPath, false)
	if err != nil && !os.IsNotExist(err) {
		logger.Logger.Warnf("读取非ugc模组目录失败, path: %s, err: %v", g.notUgcPath, err)
	}
	for _, dir := range modDirs {
		if strings.HasPrefix(dir, "workshop") {
			parts := strings.Split(dir, "-")
			if len(parts) == 2 {
				idStr := parts[len(parts)-1]
				id, err := strconv.Atoi(idStr)
				if err == nil {
					downloadedMods = append(downloadedMods, DownloadedMod{
						ID:        id,
						LocalSize: "0",
					})
				}
			}
		}
	}

	// 获取ugc
	// 统一模组配置下各分世界共享同一套模组，但导入存档或游戏服务端自行下载可能只
	// 填充了部分分世界目录，这里回退到实际存在模组目录的分世界，避免固定读第一个分
	// 世界(Master)时因目录缺失导致 EnsureFileExists 失败、获取已下载模组失败。
	gameAcfPath := fmt.Sprintf("%s/%s/appworkshop_322330.acf", g.ugcPath, g.resolveUgcWorld("content/322330"))
	err = utils.EnsureFileExists(gameAcfPath)
	if err != nil {
		logger.Logger.Errorf("EnsureFileExists失败, path: %v", gameAcfPath)
	} else if gameAcfParser, err := utils.NewParser(gameAcfPath); err != nil {
		logger.Logger.Warnf("获取acf文件失败：%v", err)
	} else {
		mods := gameAcfParser.ListWorkshopItemsInstalled()
		for _, mod := range mods {
			id, err := strconv.Atoi(mod.Name)
			if err != nil {
				id = 0
			}

			downloadedMods = append(downloadedMods, DownloadedMod{
				ID:        id,
				LocalSize: mod.List["size"],
			})
		}
	}

	// 合并当前用户缓存中的模组，按 ID 去重，房间 dst 目录优先
	mergedMods := mergeDownloadedMods(downloadedMods, g.getUserCachedMods(username))

	return &mergedMods
}

// mergeDownloadedMods 合并房间条目与用户缓存条目，按 ID 去重：
// 房间条目优先；同一层级内后出现的条目覆盖先出现的条目（ugc 条目排在 not_ugc 之后）。
func mergeDownloadedMods(roomMods, cachedMods []DownloadedMod) []DownloadedMod {
	merged := make([]DownloadedMod, 0, len(roomMods)+len(cachedMods))
	index := make(map[int]int, len(roomMods)+len(cachedMods))

	for _, mod := range roomMods {
		if mod.ID > 0 {
			if idx, ok := index[mod.ID]; ok {
				merged[idx] = mod
				continue
			}
			index[mod.ID] = len(merged)
		}
		merged = append(merged, mod)
	}

	for _, mod := range cachedMods {
		if mod.ID > 0 {
			if _, ok := index[mod.ID]; ok {
				continue
			}
			index[mod.ID] = len(merged)
		}
		merged = append(merged, mod)
	}

	return merged
}

// resolveUgcWorld 按 worldSaveData 顺序返回 ugc 目录下第一个存在相对路径 rel 的分世界名。
//
// 统一模组配置(ModInOne)下各分世界共享同一套模组，但导入存档或游戏服务端自行下载
// 模组时可能只填充了部分分世界目录（例如只有 Caves 而没有 Master）。若固定读第一个
// 分世界，会因目录/文件缺失导致“获取模组配置失败”。这里返回第一个实际存在 rel 的分
// 世界（因此第一个分世界存在时仍优先使用它）；若都不存在则回退到第一个分世界名，保持
// 原有报错语义。rel 可为目录(如 "content/322330")或具体文件(如
// "content/322330/<id>/modinfo.lua")。
func (g *Game) resolveUgcWorld(rel string) string {
	if len(g.worldSaveData) == 0 {
		return ""
	}
	for _, world := range g.worldSaveData {
		if utils.FileDirectoryExists(fmt.Sprintf("%s/%s/%s", g.ugcPath, world.WorldName, rel)) {
			return world.WorldName
		}
	}
	return g.worldSaveData[0].WorldName
}

// modConfigKey 返回模组在 modoverrides.lua 中的键名。
func modConfigKey(modID int) string {
	if modID == 0 {
		return "client_mods_disabled"
	}

	return fmt.Sprintf("workshop-%d", modID)
}

func cloneConfigOptions(options map[string]any) map[string]any {
	cloned := make(map[string]any, len(options))
	for key, value := range options {
		cloned[key] = value
	}

	return cloned
}

// getModWorldIndex 返回世界在 g.worlds 中的下标。
func (g *Game) getModWorldIndex(worldID int) (int, error) {
	for i := range *g.worlds {
		if (*g.worlds)[i].ID == worldID {
			return i, nil
		}
	}

	return -1, fmt.Errorf("世界不存在: %d", worldID)
}

// getModTargetContent 返回当前配置目标的 modoverrides 内容：
// ModInOne 时是房间，否则是当前选中的世界。
func (g *Game) getModTargetContent(worldID int) (string, error) {
	if g.room.ModInOne {
		return g.room.ModData, nil
	}

	idx, err := g.getModWorldIndex(worldID)
	if err != nil {
		return "", err
	}

	return (*g.worlds)[idx].ModData, nil
}

// parseModORCollection 解析 modoverrides 内容，空内容视为空集合。
func parseModORCollection(parser *ModORParser, content, lang string) (ModORCollection, error) {
	if content == "" {
		return make(ModORCollection), nil
	}

	mods, err := parser.Parse(content, lang)
	if err != nil {
		return nil, err
	}
	if mods == nil {
		return make(ModORCollection), nil
	}

	return mods, nil
}

// getModConfigEntry 读取当前目标（房间或指定世界）中某模组的 modoverrides 条目。
// found 表示条目是否存在；enabled=false 的条目也会返回。
func (g *Game) getModConfigEntry(worldID, modID int) (*ModORConfig, bool, error) {
	content, err := g.getModTargetContent(worldID)
	if err != nil {
		return nil, false, err
	}
	if content == "" {
		return nil, false, nil
	}

	parser := NewModORParser()
	defer parser.close()

	mods, err := parser.Parse(content, g.lang)
	if err != nil {
		return nil, false, err
	}

	entry, ok := mods[modConfigKey(modID)]
	if !ok || entry == nil {
		return nil, false, nil
	}

	return entry, true, nil
}

func (g *Game) getModConfigureOptions(worldID, modID int, ugc bool, username string) (*[]ConfigurationOption, error) {
	var modinfoLuaPath string
	if g.room.ModInOne {
		if ugc {
			// 统一模组配置下各分世界共享同一套模组，但导入存档或游戏服务端自行下载可能
			// 只填充了部分分世界目录，这里回退到实际含有该模组的分世界，避免固定读第一个
			// 分世界(Master)时因 modinfo.lua 缺失导致获取模组配置失败。
			rel := fmt.Sprintf("content/322330/%d/modinfo.lua", modID)
			if worldName := g.resolveUgcWorld(rel); worldName != "" {
				modinfoLuaPath = fmt.Sprintf("%s/%s/%s", g.ugcPath, worldName, rel)
			}
		} else {
			modinfoLuaPath = fmt.Sprintf("%s/workshop-%d/modinfo.lua", g.notUgcPath, modID)
		}
	} else {
		if ugc {
			if idx, err := g.getModWorldIndex(worldID); err == nil {
				candidate := fmt.Sprintf("%s/%s/content/322330/%d/modinfo.lua", g.ugcPath, (*g.worlds)[idx].WorldName, modID)
				if utils.FileDirectoryExists(candidate) {
					modinfoLuaPath = candidate
				}
			}
			if modinfoLuaPath == "" {
				// 所选世界可能没有该模组（例如导入存档只填充了部分分世界），
				// 配置结构本身不区分世界，这里回退到任一包含该模组的世界。
				rel := fmt.Sprintf("content/322330/%d/modinfo.lua", modID)
				if worldName := g.resolveUgcWorld(rel); worldName != "" {
					modinfoLuaPath = fmt.Sprintf("%s/%s/%s", g.ugcPath, worldName, rel)
				}
			}
		} else {
			modinfoLuaPath = fmt.Sprintf("%s/workshop-%d/modinfo.lua", g.notUgcPath, modID)
		}
	}

	if modinfoLuaPath == "" {
		return nil, fmt.Errorf("模组 modinfo.lua 路径为空, modID: %d", modID)
	}

	// 模组可能只存在于用户缓存（当前房间尚未恢复），此时从用户缓存读取 modinfo。
	if !utils.FileDirectoryExists(modinfoLuaPath) && modID > 0 && username != "" {
		var cachePath string
		if ugc {
			cachePath = fmt.Sprintf("%s/modinfo.lua", userModUgcContentPath(username, modID))
		} else {
			cachePath = fmt.Sprintf("%s/modinfo.lua", userModNotUgcContentPath(username, modID))
		}
		if utils.FileDirectoryExists(cachePath) {
			modinfoLuaPath = cachePath
		}
	}

	parser, err := NewModInfoParser(modinfoLuaPath, modID)
	if err != nil {
		logger.Logger.Errorf("读取modinfo文件失败, err: %v", err)
		return parser.Configuration, err
	}

	err = parser.Parse(g.lang)
	if err != nil {
		logger.Logger.Errorf("解析modinfo文件失败, err: %v", err)
		return parser.Configuration, err
	}

	return parser.Configuration, nil
}

// getModDefaultConfig 返回模组在 modinfo.lua 中声明的默认配置。
func (g *Game) getModDefaultConfig(worldID, modID int, ugc bool, username string) (map[string]any, error) {
	config := make(map[string]any)
	if modID <= 0 {
		return config, nil
	}

	options, err := g.getModConfigureOptions(worldID, modID, ugc, username)
	if err != nil {
		return nil, err
	}

	for _, option := range *options {
		config[option.Name] = option.Default
	}

	return config, nil
}

// mergeModConfigOptions 以当前 modinfo.lua 的配置项为准合并已保存配置：
// 仍存在的键沿用保存值，缺失的键补默认值，模组更新后已删除的键不再写回。
func (g *Game) mergeModConfigOptions(worldID, modID int, ugc bool, username string, configurationOptions map[string]any) (map[string]any, error) {
	options, err := g.getModConfigureOptions(worldID, modID, ugc, username)
	if err != nil {
		return nil, err
	}

	merged := make(map[string]any, len(*options))
	for _, option := range *options {
		if value, ok := configurationOptions[option.Name]; ok {
			merged[option.Name] = value
			continue
		}
		merged[option.Name] = option.Default
	}

	return merged, nil
}

func (g *Game) enableModInContent(content, key string, options map[string]any) (string, bool, error) {
	parser := NewModORParser()
	defer parser.close()

	mods, err := parseModORCollection(parser, content, g.lang)
	if err != nil {
		return "", false, err
	}

	// 已经启用的条目保持原有配置，避免重复启用时把用户配置重置为默认值。
	if existing := mods[key]; existing != nil && existing.Enabled {
		return content, false, nil
	}

	mods[key] = &ModORConfig{
		ConfigurationOptions: cloneConfigOptions(options),
		Enabled:              true,
	}

	return mods.ToLuaCode(), true, nil
}

// modEnableWithConfig 启用模组并使用给定配置；已启用的世界保留各自配置。
func (g *Game) modEnableWithConfig(modID int, configurationOptions map[string]any) error {
	g.modMutex.Lock()
	defer g.modMutex.Unlock()

	key := modConfigKey(modID)
	if g.room.ModInOne {
		newContent, changed, err := g.enableModInContent(g.room.ModData, key, configurationOptions)
		if err != nil {
			return err
		}
		if !changed {
			return nil
		}
		g.room.ModData = newContent
		return g.saveMods()
	}

	changed := false
	for i := range *g.worlds {
		newContent, worldChanged, err := g.enableModInContent((*g.worlds)[i].ModData, key, configurationOptions)
		if err != nil {
			return err
		}
		if !worldChanged {
			continue
		}
		(*g.worlds)[i].ModData = newContent
		changed = true
	}
	if !changed {
		return nil
	}

	return g.saveMods()
}

func (g *Game) modEnable(worldID, modID int, ugc bool) error {
	config, err := g.getModDefaultConfig(worldID, modID, ugc, "")
	if err != nil {
		logger.Logger.Debugf("这里出问题?, err: %v", err)
		return err
	}

	return g.modEnableWithConfig(modID, config)
}

func (g *Game) saveMods() error {
	var modContent string

	for idx, world := range *g.worlds {
		if g.room.ModInOne {
			modContent = g.room.ModData
		} else {
			modContent = world.ModData
		}
		err := utils.TruncAndWriteFile(g.worldSaveData[idx].modOverridesPath, modContent)
		if err != nil {
			return err
		}
	}

	return nil
}

func (g *Game) modConfigureOptionsValuesChange(worldID, modID int, modConfig *ModORConfig) (bool, error) {
	g.modMutex.Lock()
	defer g.modMutex.Unlock()

	modORParser := NewModORParser()
	defer modORParser.close()

	modORContent, err := g.getModTargetContent(worldID)
	if err != nil {
		logger.Logger.Debugf("这里出问题?, err: %v", err)
		return false, err
	}

	mods, err := parseModORCollection(modORParser, modORContent, g.lang)
	if err != nil {
		logger.Logger.Debugf("这里出问题?, err: %v", err)
		return false, err
	}

	modKey := modConfigKey(modID)
	entry, ok := mods[modKey]
	if !ok || entry == nil || !entry.Enabled {
		return false, nil
	}
	entry.ConfigurationOptions = cloneConfigOptions(modConfig.ConfigurationOptions)

	newModORContent := mods.ToLuaCode()

	if g.room.ModInOne {
		g.room.ModData = newModORContent
	} else {
		idx, err := g.getModWorldIndex(worldID)
		if err != nil {
			return false, err
		}
		(*g.worlds)[idx].ModData = newModORContent
	}

	if err := g.saveMods(); err != nil {
		return false, err
	}

	return true, nil
}

func (g *Game) getEnabledMods(worldID int) ([]DownloadedMod, error) {
	modORParser := NewModORParser()
	defer modORParser.close()

	modORContent, err := g.getModTargetContent(worldID)
	if err != nil {
		logger.Logger.Debugf("这里出问题?, err: %v", err)
		return []DownloadedMod{}, err
	}

	if modORContent == "" {
		return []DownloadedMod{}, nil
	}

	mods, err := modORParser.Parse(modORContent, g.lang)
	if err != nil {
		logger.Logger.Warnf("可能存在模组配置注入，已拦截: %v", err)
		return []DownloadedMod{}, err
	}

	var modsID []DownloadedMod
	for k, config := range mods {
		// enabled=false 的条目仍会留在 modoverrides.lua 里（Klei 客户端生成或导入存档会这样写），
		// 游戏并未加载它，这里必须跳过，否则禁用中的模组会被当成启用。
		if config == nil || !config.Enabled {
			continue
		}
		modIDSlice := strings.Split(k, "-")
		var modID int
		if len(modIDSlice) < 2 {
			// 禁本地配置
			modID = 0
		} else {
			modID, err = strconv.Atoi(modIDSlice[1])
			if err != nil {
				modID = 0
			}
		}
		modsID = append(modsID, DownloadedMod{
			ID: modID,
		})
	}

	return modsID, nil
}

func (g *Game) modDisable(modID int) error {
	g.modMutex.Lock()
	defer g.modMutex.Unlock()

	modORParser := NewModORParser()
	defer modORParser.close()

	modKey := modConfigKey(modID)
	if g.room.ModInOne {
		mods, err := parseModORCollection(modORParser, g.room.ModData, g.lang)
		if err != nil {
			logger.Logger.Debugf("这里出问题?, err: %v", err)
			return err
		}
		delete(mods, modKey)
		g.room.ModData = mods.ToLuaCode()
	} else {
		for i := range *g.worlds {
			mods, err := parseModORCollection(modORParser, (*g.worlds)[i].ModData, g.lang)
			if err != nil {
				logger.Logger.Debugf("这里出问题?, err: %v", err)
				return err
			}
			delete(mods, modKey)
			(*g.worlds)[i].ModData = mods.ToLuaCode()
		}
	}

	return g.saveMods()
}

type DeleteModInfo struct {
	ID      int    `json:"id"`
	FileUrl string `json:"file_url"`
}

func (g *Game) deleteMod(modID int, fileURL string) error {
	var ugc bool

	if fileURL == "" {
		ugc = true
	}

	if ugc {
		g.acfMutex.Lock()
		defer g.acfMutex.Unlock()

		acfID := strconv.Itoa(modID)

		for _, world := range g.worldSaveData {
			gameAcfPath := fmt.Sprintf("%s/%s/appworkshop_322330.acf", g.ugcPath, world.WorldName)

			// 用户缓存独有的模组可能不在房间 acf 中，文件或条目不存在时跳过 acf 处理
			if utils.FileDirectoryExists(gameAcfPath) {
				gameAcfParser, err := utils.NewParser(gameAcfPath)
				if err != nil {
					logger.Logger.Errorf("读取acf文件失败, path: %v, err: %v", gameAcfPath, err)
					return err
				}
				if gameAcfParser.Root != nil {
					if _, err = gameAcfParser.GetWorkshopItemsInstalled(acfID); err == nil {
						if err = gameAcfParser.RemoveWorkshopItemsInstalled(acfID); err != nil {
							return err
						}

						writtenContent := strings.Join(gameAcfParser.Format(), "\n")
						if err = utils.TruncAndWriteFile(gameAcfPath, writtenContent); err != nil {
							return err
						}
					}
				}
			}

			modPath := fmt.Sprintf("%s/%s/content/322330/%d", g.ugcPath, world.WorldName, modID)
			if err := utils.RemoveDir(modPath); err != nil {
				logger.Logger.Errorf("删除模组失败, err: %v", err)
				return err
			}
		}
	} else {
		err := utils.RemoveDir(fmt.Sprintf("%s/workshop-%d", g.notUgcPath, modID))
		if err != nil {
			logger.Logger.Errorf("删除模组失败, err: %v", err)
			return err
		}
	}

	return nil
}

func (g *Game) deleteAcf() error {
	for _, world := range g.worldSaveData {
		gameAcfPath := fmt.Sprintf("%s/%s/appworkshop_322330.acf", g.ugcPath, world.WorldName)
		err := utils.RemoveFile(gameAcfPath)
		if err != nil {
			return err
		}
	}

	dmpModDownloadAcfPath := fmt.Sprintf("%s/mods/ugc/%s/steamapps/workshop/appworkshop_322330.acf", constant.DmpFiles, g.clusterName)
	_ = utils.RemoveFile(dmpModDownloadAcfPath)

	return nil
}
