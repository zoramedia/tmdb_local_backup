# TMDB 本地镜像 / 缓存代理

自建 TMDB 数据镜像：预先爬取主流影视数据存本地，对外提供**与 TMDB v3 完全兼容的接口**。刮削器直接把 API 地址指向本服务即可，本地未命中时自动回源 TMDB 并回填，彻底解决 TMDB 限流/被墙问题。

## 特性

- **匿名兼容接口** `/3/*`：`movie`/`tv`/`person` 详情、`search`、`find`、`configuration`，未命中自动回源并回填本地
- **匿名图片代理** `/t/p/{size}{path}`：代理到 `wsrv.nl`（图片走 image.tmdb.org 镜像）
- **全量预爬**：基于 TMDB 每日 `export` 文件拿全量 ID，按 `popularity` 排序抓取，支持断点续爬
- **中文优先**：`zh-CN` 为主，`overview`/`title` 等空字段自动用 `en-US` 回退补齐
- **Web 管理界面**（需登录）：海报墙浏览、搜索、实时爬取进度、详情页
- **SQLite 存储**：完整 detail JSON（含 credits/images/videos/external_ids），图片不落盘只存 path

## 快速开始（Docker）

需要 Go 1.25+ 和 C 编译器（用于构建 SQLite 静态二进制），以及 Docker Engine + Compose v2。

```bash
git clone https://github.com/zoramedia/tmdb_local_backup.git
cd tmdb_local_backup
cp config.example.yaml config.yaml
# 编辑 config.yaml：填入 TMDB API Key，并修改 auth.password（默认 change_me）
./build.sh
docker compose up -d --build
```

> config.yaml 为本机配置（含 TMDB API Key），已被 .gitignore 忽略；模板见 config.example.yaml。
> tmdb-backup 为本地构建产物，同样不提交到 Git。

服务默认在宿主机 **18898** 端口（容器内 8080）：

- 管理界面: http://localhost:18898/  （默认 admin / change_me）
- 匿名 API:  http://localhost:18898/3/movie/550?api_key=任意值
- 图片代理:  http://localhost:18898/t/p/w500/<path>.jpg

> 匿名接口不校验 `api_key`（本地镜像无需真实 key），刮削器填任意字符串即可。

## 刮削器接入

把刮削器的 TMDB API base 改为本服务地址即可，例如：

- API Base: `http://<你的IP>:18898/3`
- Image Base: `http://<你的IP>:18898/t/p`

## 预爬数据

### 方式一：Web 界面
登录后点右上角「开始预爬」，后台异步抓取 movie+tv，进度实时刷新。

### 方式二：命令行（一次性全量）
```bash
# serve 模式启动即后台预爬
docker compose run --rm tmdb-backup -mode serve -auto-crawl=true -kinds movie,tv

# 或纯预爬模式（跑完退出，适合 cron）
docker compose run --rm tmdb-backup -mode crawl -kinds movie,tv,person
```

### 数据量参考（全量 export）

| 类型 | 条目数 | 说明 |
|---|---|---|
| movie | ~122 万 | 用 `min_popularity` 可大幅缩小 |
| tv | ~22 万 | |
| person | ~480 万 | 建议靠 `fetch_persons` 按 credits 关联抓取 |

`min_popularity` 设 `5` 约保留主流 8~10 万条，几小时可爬完；设 `0` 为全量，耗时数天。断点续爬：重启后自动从队列 `pending` 继续。

## 兼容端点一览

| 端点 | 本地命中 | 未命中 |
|---|---|---|
| `GET /3/movie/{id}` | ✅ | 回源+回填 |
| `GET /3/tv/{id}` | ✅ | 回源+回填 |
| `GET /3/person/{id}` | ✅ | 回源+回填 |
| `GET /3/search/{movie\|tv\|person\|multi}` | ✅ | 回源透传 |
| `GET /3/find/{imdb_id}` | ✅(imdb) | 回源透传 |
| `GET /3/configuration` | ✅(缓存) | 回源+缓存 |
| 其它 `/3/*`（如 season/credits 子路径） | — | 回源透传 |
| `GET /t/p/{size}{path}` | 实时代理 wsrv.nl | — |

## 配置项

见 `config.yaml`，可用环境变量覆盖：
`TMDB_API_BASE` `TMDB_API_KEY` `TMDB_IMAGE_PROXY_TEMPLATE` `TMDB_DB_PATH` `TMDB_LISTEN_ADDR` `TMDB_AUTH_USER` `TMDB_AUTH_PASS` `TMDB_SESSION_SECRET`

## 本地开发

```bash
go build -o tmdb-backup ./cmd/server
./tmdb-backup -config config.yaml -mode serve
```

## 架构

```
cmd/server         入口(serve/crawl 模式)
internal/config    配置(yaml + env)
internal/store     SQLite 存储 + 队列 + 断点状态
internal/tmdb      TMDB 客户端(限流/429退避/中英回退)
internal/crawler   export 加载 + 并发抓取 + 关联发现
internal/api       兼容 API + 图片代理 + 认证 + Web UI
```
