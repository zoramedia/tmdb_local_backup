package config

import (
	"os"

	"github.com/tmdb-backup/tmdb-backup/internal/license"
	"gopkg.in/yaml.v3"
)

// Config 全局配置
type Config struct {
	// TMDB API 代理地址（形如 https://nn4k.qzz.io，不带尾部斜杠）
	APIBase string `yaml:"api_base"`
	// TMDB API Key
	APIKey string `yaml:"api_key"`
	// 图片代理模板，{size} 与 {path} 会被替换
	// 例：https://wsrv.nl/?url=https://image.tmdb.org/t/p/{size}{path}
	ImageProxyTemplate string `yaml:"image_proxy_template"`

	// SQLite 数据库文件路径
	DBPath string `yaml:"db_path"`

	// HTTP 服务监听地址
	ListenAddr string `yaml:"listen_addr"`

	// 爬虫配置
	Crawler CrawlerConfig `yaml:"crawler"`

	// 主语言与回退语言
	Language         string `yaml:"language"`
	FallbackLanguage string `yaml:"fallback_language"`

	// 版本许可: personal(个人版) / ultimate(旗舰版)
	License    string `yaml:"license"`
	LicenseKey string `yaml:"license_key"`

	// Web 管理界面登录凭据（匿名 API 与图片代理不受影响）
	Auth AuthConfig `yaml:"auth"`
}

// AuthConfig Web 管理界面认证
type AuthConfig struct {
	Username     string `yaml:"username"`
	Password     string `yaml:"password"`
	SessionSecret string `yaml:"session_secret"`
}

// CrawlerConfig 爬虫参数
type CrawlerConfig struct {
	// 并发 worker 数
	Concurrency int `yaml:"concurrency"`
	// 每次请求最小间隔（毫秒），用于软限流
	MinIntervalMS int `yaml:"min_interval_ms"`
	// 单条最大重试次数
	MaxRetries int `yaml:"max_retries"`
	// 429/5xx 退避基准（毫秒）
	BackoffBaseMS int `yaml:"backoff_base_ms"`
	// popularity 阈值，低于该值的条目跳过（0 表示全量）
	MinPopularity float64 `yaml:"min_popularity"`
	// 是否抓取关联 person
	FetchPersons bool `yaml:"fetch_persons"`
	// export 缓存目录
	ExportDir string `yaml:"export_dir"`
}

// Default 返回带默认值的配置
func Default() *Config {
	return &Config{
		APIBase:            "https://nn4k.qzz.io",
		APIKey:             "",
		ImageProxyTemplate: "https://wsrv.nl/?url=https://image.tmdb.org/t/p/{size}{path}",
		DBPath:             "./data/tmdb.db",
		ListenAddr:         ":8080",
		Language:           "zh-CN",
		FallbackLanguage:   "en-US",
		License:            "personal", // personal / ultimate
		Auth: AuthConfig{
			Username:      "admin",
			Password:      "admin",
			SessionSecret: "",
		},
		Crawler: CrawlerConfig{
			Concurrency:   8,
			MinIntervalMS: 60,
			MaxRetries:    5,
			BackoffBaseMS: 1000,
			MinPopularity: 0,
			FetchPersons:  true,
			ExportDir:     "./data/exports",
		},
	}
}

// Load 从文件加载配置（不存在则用默认值），并用环境变量覆盖
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, err
			}
		}
	}
	applyEnv(cfg)
	return cfg, nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("TMDB_API_BASE"); v != "" {
		cfg.APIBase = v
	}
	if v := os.Getenv("TMDB_API_KEY"); v != "" {
		cfg.APIKey = v
	}
	if v := os.Getenv("TMDB_IMAGE_PROXY_TEMPLATE"); v != "" {
		cfg.ImageProxyTemplate = v
	}
	if v := os.Getenv("TMDB_DB_PATH"); v != "" {
		cfg.DBPath = v
	}
	if v := os.Getenv("TMDB_LISTEN_ADDR"); v != "" {
		cfg.ListenAddr = v
	}
	if v := os.Getenv("TMDB_AUTH_USER"); v != "" {
		cfg.Auth.Username = v
	}
	if v := os.Getenv("TMDB_AUTH_PASS"); v != "" {
		cfg.Auth.Password = v
	}
	if v := os.Getenv("TMDB_SESSION_SECRET"); v != "" {
		cfg.Auth.SessionSecret = v
	}
	if v := os.Getenv("TMDB_LICENSE_KEY"); v != "" {
		cfg.LicenseKey = v
	}
}

// IsUltimate 检查当前配置是否为旗舰版
func (c *Config) IsUltimate() bool {
	if c.LicenseKey == "" {
		return false
	}
	edition, _, valid := license.Validate(c.LicenseKey)
	return valid && edition == "ultimate"
}

// LicenseInfo 返回许可信息供 dashboard 展示
func (c *Config) LicenseInfo() (edition string, expireDate string) {
	if c.LicenseKey == "" {
		return "personal", ""
	}
	edition, expireDate, _ = license.Validate(c.LicenseKey)
	if edition == "personal" || edition == "invalid" {
		return "personal", ""
	}
	return edition, expireDate
}
