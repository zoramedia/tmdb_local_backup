package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Store 封装 SQLite 存储
type Store struct {
	db  *sql.DB
	fts bool // FTS5 全文索引是否可用
}

// Open 打开（或创建）数据库并执行迁移
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("创建数据目录失败: %w", err)
		}
	}

	dsn := path + "?_journal_mode=WAL&_synchronous=NORMAL&_busy_timeout=15000&cache=shared"
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite 写入串行化，避免 database is locked
	db.SetConnMaxLifetime(time.Hour)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	s.setupFTS()
	return s, nil
}

// Close 关闭数据库
func (s *Store) Close() error { return s.db.Close() }

// DB 暴露底层连接（供只读查询）
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS movies (
    id           INTEGER PRIMARY KEY,
    title        TEXT,
    original_title TEXT,
    release_date TEXT,
    year         INTEGER,
    popularity   REAL,
    vote_average REAL,
    imdb_id      TEXT,
    poster_path  TEXT,
    data         TEXT NOT NULL,      -- 完整 detail JSON（含 credits/images/videos/external_ids）
    updated_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_movies_title ON movies(title);
CREATE INDEX IF NOT EXISTS idx_movies_orig  ON movies(original_title);
CREATE INDEX IF NOT EXISTS idx_movies_pop   ON movies(popularity);
CREATE INDEX IF NOT EXISTS idx_movies_imdb  ON movies(imdb_id);

CREATE TABLE IF NOT EXISTS tv (
    id           INTEGER PRIMARY KEY,
    name         TEXT,
    original_name TEXT,
    first_air_date TEXT,
    year         INTEGER,
    popularity   REAL,
    vote_average REAL,
    poster_path  TEXT,
    data         TEXT NOT NULL,
    updated_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tv_name ON tv(name);
CREATE INDEX IF NOT EXISTS idx_tv_orig ON tv(original_name);
CREATE INDEX IF NOT EXISTS idx_tv_pop  ON tv(popularity);

-- 剧集分季逐集详情（/tv/{id}/season/{n} 返回，含每集标题/简介/剧照/嘉宾）
CREATE TABLE IF NOT EXISTS tv_seasons (
    tv_id         INTEGER NOT NULL,
    season_number INTEGER NOT NULL,
    data          TEXT NOT NULL,
    updated_at    INTEGER NOT NULL,
    PRIMARY KEY (tv_id, season_number)
);

CREATE TABLE IF NOT EXISTS persons (
    id           INTEGER PRIMARY KEY,
    name         TEXT,
    popularity   REAL,
    profile_path TEXT,
    data         TEXT NOT NULL,
    updated_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_persons_name ON persons(name);
CREATE INDEX IF NOT EXISTS idx_persons_pop  ON persons(popularity);
-- 爬取进度状态：记录每个类型 export 的处理游标与完成情况
CREATE TABLE IF NOT EXISTS crawl_state (
    key        TEXT PRIMARY KEY,   -- 形如 movie / tv / person
    total      INTEGER NOT NULL DEFAULT 0,
    done       INTEGER NOT NULL DEFAULT 0,
    failed     INTEGER NOT NULL DEFAULT 0,
    export_date TEXT,
    updated_at INTEGER NOT NULL DEFAULT 0
);

-- 待抓取队列（记录 export 中所有 id 及其处理状态，支持断点续爬）
CREATE TABLE IF NOT EXISTS crawl_queue (
    kind    TEXT NOT NULL,          -- movie / tv / person
    id      INTEGER NOT NULL,
    pop     REAL NOT NULL DEFAULT 0,
    status  INTEGER NOT NULL DEFAULT 0,  -- 0=待处理 1=完成 2=失败 3=不存在(404)
    PRIMARY KEY (kind, id)
);
CREATE INDEX IF NOT EXISTS idx_queue_status ON crawl_queue(kind, status, pop DESC);

-- configuration 缓存
CREATE TABLE IF NOT EXISTS kv (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- 用户与订阅管理
CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,                  -- bcrypt
    role          TEXT NOT NULL DEFAULT 'user',   -- admin / user
    remark        TEXT DEFAULT '',
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS subscriptions (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan       TEXT NOT NULL,    -- monthly/quarterly/semi_annual/annual/five_year/custom/quota_1k/quota_5k...
    start_date INTEGER NOT NULL,
    end_date   INTEGER NOT NULL,
    status     TEXT NOT NULL DEFAULT 'active',
    remark     TEXT DEFAULT '',
    quota_total INTEGER DEFAULT 0,  -- 0=时间模式, >0=流量模式(总配额)
    quota_used  INTEGER DEFAULT 0,  -- 已用配额
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_subs_user ON subscriptions(user_id, status);

CREATE TABLE IF NOT EXISTS api_keys (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id          INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key              TEXT UNIQUE NOT NULL,
    name             TEXT DEFAULT '',
    created_at       INTEGER NOT NULL,
    last_validated_at INTEGER DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_keys_key ON api_keys(key);

-- 卡密（预生成，用户注册时消费）
CREATE TABLE IF NOT EXISTS card_codes (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    code       TEXT UNIQUE NOT NULL,
    plan       TEXT NOT NULL,       -- monthly/quarterly/.../custom
    status     TEXT NOT NULL DEFAULT 'unused',
    used_by    INTEGER REFERENCES users(id),
    used_at    INTEGER DEFAULT 0,
    days       INTEGER DEFAULT 0,   -- 自定义天数(>0时覆盖plan默认天数)
    quota      INTEGER DEFAULT 0,   -- 流量额度(>0启用流量模式)
    created_at INTEGER NOT NULL,
    created_by INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_card_code ON card_codes(code);
`
	_, err := s.db.Exec(schema)
	if err != nil {
		return err
	}
	// 迁移: 为旧 subscriptions 表加 quota 列（忽略已存在错误）
	s.db.Exec(`ALTER TABLE subscriptions ADD COLUMN quota_total INTEGER DEFAULT 0`)
	s.db.Exec(`ALTER TABLE subscriptions ADD COLUMN quota_used INTEGER DEFAULT 0`)
	s.db.Exec(`ALTER TABLE card_codes ADD COLUMN days INTEGER DEFAULT 0`)
	s.db.Exec(`ALTER TABLE card_codes ADD COLUMN quota INTEGER DEFAULT 0`)
	return nil
}

// FTSEnabled 返回 FTS5 全文索引是否可用
func (s *Store) FTSEnabled() bool { return s.fts }

// setupFTS 尝试建立 FTS5 trigram 全文索引 + 同步触发器（best-effort）。
// 若当前 sqlite 未编译 FTS5，则静默降级到 LIKE 搜索。
func (s *Store) setupFTS() {
	// 探测 FTS5 是否可用
	if _, err := s.db.Exec(`CREATE VIRTUAL TABLE IF NOT EXISTS _fts_probe USING fts5(x, tokenize='trigram')`); err != nil {
		s.fts = false
		return
	}
	s.db.Exec(`DROP TABLE IF EXISTS _fts_probe`)

	ftsSchema := `
CREATE VIRTUAL TABLE IF NOT EXISTS movies_fts USING fts5(
    title, original_title, content='movies', content_rowid='id', tokenize='trigram'
);
CREATE VIRTUAL TABLE IF NOT EXISTS tv_fts USING fts5(
    name, original_name, content='tv', content_rowid='id', tokenize='trigram'
);
CREATE VIRTUAL TABLE IF NOT EXISTS persons_fts USING fts5(
    name, content='persons', content_rowid='id', tokenize='trigram'
);

-- movies 同步触发器
CREATE TRIGGER IF NOT EXISTS movies_ai AFTER INSERT ON movies BEGIN
  INSERT INTO movies_fts(rowid,title,original_title) VALUES(new.id,new.title,new.original_title);
END;
CREATE TRIGGER IF NOT EXISTS movies_ad AFTER DELETE ON movies BEGIN
  INSERT INTO movies_fts(movies_fts,rowid,title,original_title) VALUES('delete',old.id,old.title,old.original_title);
END;
CREATE TRIGGER IF NOT EXISTS movies_au AFTER UPDATE ON movies BEGIN
  INSERT INTO movies_fts(movies_fts,rowid,title,original_title) VALUES('delete',old.id,old.title,old.original_title);
  INSERT INTO movies_fts(rowid,title,original_title) VALUES(new.id,new.title,new.original_title);
END;

-- tv 同步触发器
CREATE TRIGGER IF NOT EXISTS tv_ai AFTER INSERT ON tv BEGIN
  INSERT INTO tv_fts(rowid,name,original_name) VALUES(new.id,new.name,new.original_name);
END;
CREATE TRIGGER IF NOT EXISTS tv_ad AFTER DELETE ON tv BEGIN
  INSERT INTO tv_fts(tv_fts,rowid,name,original_name) VALUES('delete',old.id,old.name,old.original_name);
END;
CREATE TRIGGER IF NOT EXISTS tv_au AFTER UPDATE ON tv BEGIN
  INSERT INTO tv_fts(tv_fts,rowid,name,original_name) VALUES('delete',old.id,old.name,old.original_name);
  INSERT INTO tv_fts(rowid,name,original_name) VALUES(new.id,new.name,new.original_name);
END;

-- persons 同步触发器
CREATE TRIGGER IF NOT EXISTS persons_ai AFTER INSERT ON persons BEGIN
  INSERT INTO persons_fts(rowid,name) VALUES(new.id,new.name);
END;
CREATE TRIGGER IF NOT EXISTS persons_ad AFTER DELETE ON persons BEGIN
  INSERT INTO persons_fts(persons_fts,rowid,name) VALUES('delete',old.id,old.name);
END;
CREATE TRIGGER IF NOT EXISTS persons_au AFTER UPDATE ON persons BEGIN
  INSERT INTO persons_fts(persons_fts,rowid,name) VALUES('delete',old.id,old.name);
  INSERT INTO persons_fts(rowid,name) VALUES(new.id,new.name);
END;
`
	if _, err := s.db.Exec(ftsSchema); err != nil {
		s.fts = false
		return
	}
	s.fts = true

	// 回填：已有数据（首次启用 FTS 时）灌入索引
	s.db.Exec(`INSERT INTO movies_fts(rowid,title,original_title)
		SELECT id,title,original_title FROM movies WHERE id NOT IN (SELECT rowid FROM movies_fts)`)
	s.db.Exec(`INSERT INTO tv_fts(rowid,name,original_name)
		SELECT id,name,original_name FROM tv WHERE id NOT IN (SELECT rowid FROM tv_fts)`)
	s.db.Exec(`INSERT INTO persons_fts(rowid,name)
		SELECT id,name FROM persons WHERE id NOT IN (SELECT rowid FROM persons_fts)`)
}
