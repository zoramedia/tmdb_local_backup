package main

import (
	"context"
	"flag"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tmdb-backup/tmdb-backup/internal/api"
	"github.com/tmdb-backup/tmdb-backup/internal/cache"
	"github.com/tmdb-backup/tmdb-backup/internal/config"
	"github.com/tmdb-backup/tmdb-backup/internal/crawler"
	"github.com/tmdb-backup/tmdb-backup/internal/store"
	"github.com/tmdb-backup/tmdb-backup/internal/tmdb"
	"go.uber.org/zap"
)

func main() {
	var (
		configPath = flag.String("config", "config.yaml", "配置文件路径")
		mode       = flag.String("mode", "serve", "运行模式: serve(服务) | crawl(全量预爬) | update(增量更新)")
		kinds      = flag.String("kinds", "movie,tv", "预爬类型，逗号分隔: movie,tv,person")
		autoCrawl  = flag.Bool("auto-crawl", false, "serve 模式下启动时自动开始后台预爬")
		startDate  = flag.String("start-date", "", "update 模式变更起始日期 YYYY-MM-DD（留空=最近24h）")
		endDate    = flag.String("end-date", "", "update 模式变更结束日期 YYYY-MM-DD")
		dailyUpdate = flag.Int("daily-update", 0, "serve 模式下每 N 小时自动增量更新一次（0=禁用，如 24）")
		noExport    = flag.Bool("no-export", false, "crawl 模式下跳过 export 加载，仅消费现有队列")
	)
	flag.Parse()

	logger, _ := zap.NewProduction()
	sugar := logger.Sugar()
	defer logger.Sync()

	cfg, err := config.Load(*configPath)
	if err != nil {
		sugar.Fatalf("加载配置失败: %v", err)
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		sugar.Fatalf("打开数据库失败: %v", err)
	}
	defer st.Close()

	if cfg.APIKey == "" {
		sugar.Warn("TMDB_API_KEY 未设置！回源和爬虫将无法工作。请通过环境变量或 config.yaml 配置。")
	}

	client := tmdb.New(tmdb.Options{
		Base:          cfg.APIBase,
		Key:           cfg.APIKey,
		Language:      cfg.Language,
		Fallback:      cfg.FallbackLanguage,
		MaxRetries:    cfg.Crawler.MaxRetries,
		BackoffBaseMS: cfg.Crawler.BackoffBaseMS,
		MinIntervalMS: cfg.Crawler.MinIntervalMS,
	}, sugar)

	cr := crawler.New(st, client, sugar,
		cfg.Crawler.Concurrency, cfg.Crawler.MinPopularity,
		cfg.Crawler.FetchPersons, cfg.Crawler.ExportDir)

	kindList := splitComma(*kinds)

	if *mode == "crawl" {
		ctx, cancel := context.WithCancel(context.Background())
		go handleSignals(cancel, sugar)
		if *noExport {
			sugar.Infof("开始消费现有队列(no-export): %v", kindList)
			if err := cr.DrainOnly(ctx, kindList); err != nil {
				sugar.Warnf("消费结束: %v", err)
			}
		} else {
			sugar.Infof("开始预爬: %v", kindList)
			if err := cr.Run(ctx, kindList); err != nil {
				sugar.Warnf("预爬结束: %v", err)
			}
		}
		sugar.Info("完成")
		return
	}

	if *mode == "update" {
		ctx, cancel := context.WithCancel(context.Background())
		go handleSignals(cancel, sugar)
		sugar.Infof("开始增量更新(changes): %v (start=%s end=%s)", kindList, *startDate, *endDate)
		if err := cr.RunChanges(ctx, kindList, *startDate, *endDate); err != nil {
			sugar.Warnf("增量更新结束: %v", err)
		}
		sugar.Info("增量更新完成")
		return
	}

	// serve 模式
	keyCache := cache.NewKeyCache(st, 1*time.Hour)
	defer keyCache.Stop()

	setupAdminUser(st, cfg, sugar)

	srv := api.NewServer(cfg, st, client, cr, keyCache, sugar)
	httpSrv := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: srv.Handler(),
	}

	if *autoCrawl {
		go func() {
			time.Sleep(3 * time.Second)
			sugar.Infof("自动后台预爬启动: %v", kindList)
			cr.Run(context.Background(), kindList)
		}()
	}

	// 每日定时增量更新（changes API）。间隔>0 时启用。
	if *dailyUpdate > 0 {
		go func() {
			ticker := time.NewTicker(time.Duration(*dailyUpdate) * time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				if cr.IsRunning() {
					sugar.Info("定时增量更新：爬虫忙，跳过本轮")
					continue
				}
				sugar.Infof("定时增量更新启动: %v", kindList)
				cr.RunChanges(context.Background(), kindList, "", "")
			}
		}()
		sugar.Infof("已启用每日增量更新，每 %d 小时一次", *dailyUpdate)
	}

	go func() {
		sugar.Infof("HTTP 服务监听 %s", cfg.ListenAddr)
		sugar.Infof("  匿名 API:  http://localhost%s/3/movie/550?api_key=%s", cfg.ListenAddr, cfg.APIKey)
		sugar.Infof("  图片代理:  http://localhost%s/t/p/w500/<path>.jpg", cfg.ListenAddr)
		sugar.Infof("  管理界面:  http://localhost%s/  (需登录)", cfg.ListenAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			sugar.Fatalf("HTTP 服务错误: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	sugar.Info("正在关闭...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	httpSrv.Shutdown(ctx)
}

func handleSignals(cancel context.CancelFunc, logger *zap.SugaredLogger) {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	logger.Info("收到停止信号，优雅退出...")
	cancel()
}

// setupAdminUser 启动时确保至少有一个管理员用户
func setupAdminUser(st *store.Store, cfg *config.Config, logger *zap.SugaredLogger) {
	user, err := st.GetUserByUsername(cfg.Auth.Username)
	if err != nil || user != nil {
		return // 已存在或查询异常，跳过
	}
	// 不存在，创建
	hash, _ := hashPassword(cfg.Auth.Password)
	id, err := st.CreateUser(cfg.Auth.Username, hash, "admin", "默认管理员")
	if err != nil {
		logger.Warnf("创建默认管理员失败: %v", err)
		return
	}
	// 自动生成一个 API 密钥
	key := genAdminKey()
	if _, e := st.CreateAPIKey(id, key, "管理员默认密钥"); e == nil {
		logger.Infof("默认管理员已创建: %s, API Key: %s", cfg.Auth.Username, key)
	}
}

func hashPassword(pw string) (string, error) {
	return api.HashPassword(pw), nil
}

func genAdminKey() string {
	return api.GenAdminKey()
}

func splitComma(s string) []string {
	var out []string
	cur := ""
	for _, c := range s {
		if c == ',' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
		} else {
			cur += string(c)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
