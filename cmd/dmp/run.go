package main

import (
	"dst-management-platform-api/aichat"
	"dst-management-platform-api/app/cloud"
	"dst-management-platform-api/app/dashboard"
	"dst-management-platform-api/app/diagnosis"
	"dst-management-platform-api/app/logs"
	"dst-management-platform-api/app/mod"
	"dst-management-platform-api/app/platform"
	"dst-management-platform-api/app/player"
	"dst-management-platform-api/app/room"
	"dst-management-platform-api/app/tools"
	"dst-management-platform-api/app/user"
	"dst-management-platform-api/cache"
	"dst-management-platform-api/constant"
	"dst-management-platform-api/database/dao"
	"dst-management-platform-api/database/db"
	"dst-management-platform-api/embedFS"
	"dst-management-platform-api/logger"
	"dst-management-platform-api/middleware"
	"dst-management-platform-api/scheduler"
	cloudsvc "dst-management-platform-api/service/cloud"
	dashboardsvc "dst-management-platform-api/service/dashboard"
	diagnosissvc "dst-management-platform-api/service/diagnosis"
	logssvc "dst-management-platform-api/service/logs"
	modsvc "dst-management-platform-api/service/mod"
	platformsvc "dst-management-platform-api/service/platform"
	playersvc "dst-management-platform-api/service/player"
	roomsvc "dst-management-platform-api/service/room"
	toolssvc "dst-management-platform-api/service/tools"
	usersvc "dst-management-platform-api/service/user"
	"dst-management-platform-api/webhook"
	"fmt"
	"net"
	"net/http"
	"runtime"

	"github.com/gin-contrib/gzip"
	ginPprof "github.com/gin-contrib/pprof"
	"github.com/gin-gonic/gin"
	static "github.com/soulteary/gin-static"
)

func run() {
	// 绑定启动参数
	bindFlags()

	// 自更新回滚守护：更新流程会以独立进程把它拉起来，它只等待新版本上报健康状态，
	// 不通往任何初始化流程，也不需要日志与数据库。
	if updateGuardState != "" {
		platformsvc.RunUpdateGuard(updateGuardState)
		return
	}

	// 打印版本
	if versionShow {
		fmt.Println(constant.Version + "\n" + runtime.Version())
		return
	}

	// 控制台命令
	if consoleCmd != "" {
		runConsole(consoleCmd, dbPath)
		return
	}

	// 初始化日志
	logger.InitLogger(logLevel)

	// 数据目录：自更新在替换二进制前会备份这里的数据库
	cache.DBPath = dbPath

	// 初始化数据库
	db.InitDB(dbPath)
	db.AutoMigrate()
	userDao := dao.NewUserDAO(db.DB)
	systemDao := dao.NewSystemDAO(db.DB)
	roomDao := dao.NewRoomDAO(db.DB)
	roomSettingDao := dao.NewRoomSettingDAO(db.DB)
	favoriteDao := dao.NewFavoriteDAO(db.DB)
	worldDao := dao.NewWorldDAO(db.DB)
	globalSettingDao := dao.NewGlobalSettingDAO(db.DB)
	uidMapDao := dao.NewUidMapDAO(db.DB)
	pluginDao := dao.NewPluginDAO(db.DB)
	dstImageDao := dao.NewDstImageDAO(db.DB)
	mapImageDao := dao.NewMapImageDAO(db.DB)
	roomAISettingDao := dao.NewRoomAISettingDAO(db.DB)
	modInfoDao := dao.NewModInfoDAO(db.DB)
	modConfigDao := dao.NewModConfigDAO(db.DB)
	bannedModDao := dao.NewBannedModDAO(db.DB)
	cloudLinkDao := dao.NewCloudLinkDAO(db.DB)
	cloudFavoriteMapDao := dao.NewCloudFavoriteMapDAO(db.DB)
	diagnosisDao := dao.NewDiagnosisDAO(db.DB)

	// 初始化缓存
	cache.InitCache()

	// 全局模组屏蔽名单以数据库为准，启动时投影到 banned_mods.txt；
	// 数据库为空时不动文件，避免清掉服主手工维护的名单
	modsvc.SyncBannedModsToFile(bannedModDao)

	// 初始化文件
	embedFS.GenerateDefaultFile()

	// 启动游戏内 AI 对话监听
	aiManager := aichat.NewManager(roomAISettingDao, systemDao, pluginDao)
	defer aiManager.Close()

	// 初始化 webhook sender
	webhook.Snd = webhook.NewSender(globalSettingDao, roomSettingDao, roomDao)

	// 开启定时任务
	scheduler.Start(roomDao, worldDao, roomSettingDao, globalSettingDao, uidMapDao)

	r := gin.New()

	// 请求日志格式
	r.Use(gin.LoggerWithConfig(gin.LoggerConfig{
		Formatter:       logger.AccessFormatter,
		Output:          logger.AccessWriter,
		SkipQueryString: true,
	}))
	// panic恢复，将panic日志写入runtime.log
	r.Use(gin.CustomRecoveryWithWriter(logger.RuntimeWriter, func(c *gin.Context, recovered interface{}) {
		logger.Logger.Errorf("panic recovered: %v", recovered)
		c.AbortWithStatus(500)
	}))
	// 静态资源缓存
	r.Use(middleware.CacheControl())

	// 启用Gzip压缩文本类型, 默认级别level6, 1kb开始压缩
	// 不能使用 gzip.WithCustomShouldCompressFn，因为c.JSON()拿不到Content-Type类型，这样需要手写write方法。
	// 先个蠢办法把，后续使用同一返回再优化这里。
	if !noHttpCompression {
		r.Use(gzip.Gzip(
			gzip.DefaultCompression,
			gzip.WithMinLength(1024),
			gzip.WithExcludedPaths([]string{
				"/" + constant.ApiVersion + "/tools/backup/download",
				"/" + constant.ApiVersion + "/cloud/archives",
				// SSE 响应必须逐条到达浏览器；gzip 会先缓冲到最小压缩长度，导致日志流长时间无输出。
				"/" + constant.ApiVersion + "/logs/content/stream",
				// 游戏安装/更新的输出是一条长时间几乎静默的流，gzip 缓冲会让进度完全看不到。
				"/" + constant.ApiVersion + "/platform/game/install/stream",
				// 平台更新的进度事件同样需要逐条到达，否则前端看不到下载百分比。
				"/" + constant.ApiVersion + "/platform/update/stream",
			}),
			// 诊断的两条 SSE 流同样要逐条送达：不足 1KB 时 gzip 中间件会把数据留在内部缓冲，
			// Flush 也不会写出，事件被整体延迟；流在 1KB 前结束时会写出「gzip 头 + 明文」的损坏响应。
			// 这里只排除事件流本身，诊断的普通 JSON 接口仍然压缩。
			gzip.WithExcludedPathsRegexs([]string{
				"^/" + constant.ApiVersion + "/diagnosis/[^/]+/events$",
				"^/" + constant.ApiVersion + "/diagnosis/[^/]+/apply/events$",
			}),
			gzip.WithExcludedExtensions([]string{
				".woff", ".woff2", ".ttf",
				".png", ".jpeg", "jpg", ".gif", ".webp", ".ico",
				".zip", ".gz", ".tar", ".rar", ".7z",
			})))
	}

	// 注册pprof路由
	if pprof {
		logger.Logger.Warn("pprof会暴露各种运行数据，请勿在生产环境开启pprof")
		ginPprof.Register(r)
	}

	if logLevel != "debug" {
		gin.SetMode(gin.ReleaseMode)
	}

	// 初始化即注册路由
	// 业务依赖统一在 service 层构造，app 层 handler 只接收 service
	roomSvc := roomsvc.New(userDao, roomDao, worldDao, roomSettingDao, favoriteDao, globalSettingDao, uidMapDao, roomAISettingDao, aiManager)
	modSvc := modsvc.New(roomDao, worldDao, userDao, modInfoDao, modConfigDao, bannedModDao)

	user.NewHandler(usersvc.New(userDao, modConfigDao)).RegisterRoutes(r)
	room.NewHandler(roomSvc).RegisterRoutes(r)
	mod.NewHandler(modSvc).RegisterRoutes(r)
	dashboard.NewHandler(dashboardsvc.New(userDao, roomDao, roomSettingDao, globalSettingDao)).RegisterRoutes(r)
	platform.NewHandler(platformsvc.New(userDao, roomDao, worldDao, systemDao, globalSettingDao, uidMapDao, pluginDao, dstImageDao, aiManager)).RegisterRoutes(r)
	logs.NewHandler(logssvc.New(userDao)).RegisterRoutes(r)
	tools.NewHandler(toolssvc.New(userDao, roomDao, worldDao, roomSettingDao, dstImageDao, mapImageDao, systemDao, roomAISettingDao, aiManager)).RegisterRoutes(r)
	player.NewHandler(playersvc.New(userDao, uidMapDao, globalSettingDao)).RegisterRoutes(r)
	cloud.NewHandler(cloudsvc.New(userDao, cloudLinkDao, cloudFavoriteMapDao, favoriteDao, roomSvc)).RegisterRoutes(r)

	diagnosisSvc := diagnosissvc.New(userDao, roomDao, worldDao, roomSettingDao, systemDao, globalSettingDao, diagnosisDao, modSvc, aiManager)
	diagnosis.NewHandler(diagnosisSvc).RegisterRoutes(r)

	r.Use(static.ServeEmbed("dist", embedFS.Dist))

	// 先监听端口，再上报"启动成功"：自更新的回滚守护靠这一步判断新版本是否真的能提供服务，
	// 端口占用之类的启动失败必须发生在健康标记之前，否则守护会误以为升级成功。
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", bindPort))
	if err != nil {
		panic(fmt.Sprintf("启动服务器失败: %s", err.Error()))
	}

	platformsvc.NotifyServerStarted()

	server := &http.Server{Handler: r}
	if cert != "" && key != "" {
		// 证书文件和私钥文件都不为空，则启动https
		err = server.ServeTLS(listener, cert, key)
	} else {
		// 否则启动http
		err = server.Serve(listener)
	}
	if err != nil {
		panic(fmt.Sprintf("启动服务器失败: %s", err.Error()))
	}
}
