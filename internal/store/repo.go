package store

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// ---------- Movie ----------

// MovieIndex 用于写入的索引字段
type MovieIndex struct {
	ID            int64
	Title         string
	OriginalTitle string
	ReleaseDate   string
	Year          int
	Popularity    float64
	VoteAverage   float64
	IMDbID        string
	PosterPath    string
}

// UpsertMovie 写入或更新电影完整 JSON + 索引字段
func (s *Store) UpsertMovie(idx MovieIndex, data []byte) error {
	_, err := s.db.Exec(`
INSERT INTO movies (id,title,original_title,release_date,year,popularity,vote_average,imdb_id,poster_path,data,updated_at)
VALUES (?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  title=excluded.title, original_title=excluded.original_title, release_date=excluded.release_date,
  year=excluded.year, popularity=excluded.popularity, vote_average=excluded.vote_average,
  imdb_id=excluded.imdb_id, poster_path=excluded.poster_path, data=excluded.data, updated_at=excluded.updated_at`,
		idx.ID, idx.Title, idx.OriginalTitle, idx.ReleaseDate, idx.Year, idx.Popularity,
		idx.VoteAverage, idx.IMDbID, idx.PosterPath, string(data), time.Now().Unix())
	return err
}

// GetMovie 返回完整 JSON（不存在返回 nil,nil）
func (s *Store) GetMovie(id int64) (json.RawMessage, error) {
	return s.getData("movies", id)
}

// ---------- TV ----------

type TVIndex struct {
	ID           int64
	Name         string
	OriginalName string
	FirstAirDate string
	Year         int
	Popularity   float64
	VoteAverage  float64
	PosterPath   string
}

func (s *Store) UpsertTV(idx TVIndex, data []byte) error {
	_, err := s.db.Exec(`
INSERT INTO tv (id,name,original_name,first_air_date,year,popularity,vote_average,poster_path,data,updated_at)
VALUES (?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  name=excluded.name, original_name=excluded.original_name, first_air_date=excluded.first_air_date,
  year=excluded.year, popularity=excluded.popularity, vote_average=excluded.vote_average,
  poster_path=excluded.poster_path, data=excluded.data, updated_at=excluded.updated_at`,
		idx.ID, idx.Name, idx.OriginalName, idx.FirstAirDate, idx.Year, idx.Popularity,
		idx.VoteAverage, idx.PosterPath, string(data), time.Now().Unix())
	return err
}

func (s *Store) GetTV(id int64) (json.RawMessage, error) {
	return s.getData("tv", id)
}

// UpsertTVSeason 写入某剧集某季的逐集详情
func (s *Store) UpsertTVSeason(tvID int64, seasonNum int, data []byte) error {
	_, err := s.db.Exec(`
INSERT INTO tv_seasons (tv_id,season_number,data,updated_at)
VALUES (?,?,?,?)
ON CONFLICT(tv_id,season_number) DO UPDATE SET data=excluded.data, updated_at=excluded.updated_at`,
		tvID, seasonNum, string(data), time.Now().Unix())
	return err
}

// GetTVSeason 返回某剧集某季逐集详情（不存在返回 nil,nil）
func (s *Store) GetTVSeason(tvID int64, seasonNum int) (json.RawMessage, error) {
	var data string
	err := s.db.QueryRow("SELECT data FROM tv_seasons WHERE tv_id=? AND season_number=?", tvID, seasonNum).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// ---------- Person ----------

type PersonIndex struct {
	ID          int64
	Name        string
	Popularity  float64
	ProfilePath string
}

func (s *Store) UpsertPerson(idx PersonIndex, data []byte) error {
	_, err := s.db.Exec(`
INSERT INTO persons (id,name,popularity,profile_path,data,updated_at)
VALUES (?,?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET
  name=excluded.name, popularity=excluded.popularity, profile_path=excluded.profile_path,
  data=excluded.data, updated_at=excluded.updated_at`,
		idx.ID, idx.Name, idx.Popularity, idx.ProfilePath, string(data), time.Now().Unix())
	return err
}

func (s *Store) GetPerson(id int64) (json.RawMessage, error) {
	return s.getData("persons", id)
}

func (s *Store) getData(table string, id int64) (json.RawMessage, error) {
	var data string
	err := s.db.QueryRow("SELECT data FROM "+table+" WHERE id=?", id).Scan(&data)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// ---------- 搜索 ----------

// SearchRow 搜索结果行（返回完整 data 供 API 组装）
type SearchRow struct {
	ID   int64
	Data json.RawMessage
}

// SearchMovies 按标题模糊搜索，按 popularity 降序
func (s *Store) SearchMovies(query string, year, limit int) ([]SearchRow, error) {
	if s.fts && ftsUsable(query) {
		q := `SELECT m.id,m.data FROM movies_fts f JOIN movies m ON m.id=f.rowid
		      WHERE movies_fts MATCH ?`
		args := []interface{}{ftsQuery(query)}
		if year > 0 {
			q += " AND m.year=?"
			args = append(args, year)
		}
		q += " ORDER BY m.popularity DESC LIMIT ?"
		args = append(args, limit)
		if rows, err := s.querySearch(q, args...); err == nil {
			return rows, nil
		}
		// FTS 出错则回退 LIKE
	}
	like := "%" + query + "%"
	q := `SELECT id,data FROM movies WHERE (title LIKE ? OR original_title LIKE ?)`
	args := []interface{}{like, like}
	if year > 0 {
		q += " AND year=?"
		args = append(args, year)
	}
	q += " ORDER BY popularity DESC LIMIT ?"
	args = append(args, limit)
	return s.querySearch(q, args...)
}

func (s *Store) SearchTV(query string, year, limit int) ([]SearchRow, error) {
	if s.fts && ftsUsable(query) {
		q := `SELECT t.id,t.data FROM tv_fts f JOIN tv t ON t.id=f.rowid
		      WHERE tv_fts MATCH ?`
		args := []interface{}{ftsQuery(query)}
		if year > 0 {
			q += " AND t.year=?"
			args = append(args, year)
		}
		q += " ORDER BY t.popularity DESC LIMIT ?"
		args = append(args, limit)
		if rows, err := s.querySearch(q, args...); err == nil {
			return rows, nil
		}
	}
	like := "%" + query + "%"
	q := `SELECT id,data FROM tv WHERE (name LIKE ? OR original_name LIKE ?)`
	args := []interface{}{like, like}
	if year > 0 {
		q += " AND year=?"
		args = append(args, year)
	}
	q += " ORDER BY popularity DESC LIMIT ?"
	args = append(args, limit)
	return s.querySearch(q, args...)
}

func (s *Store) SearchPersons(query string, limit int) ([]SearchRow, error) {
	if s.fts && ftsUsable(query) {
		q := `SELECT p.id,p.data FROM persons_fts f JOIN persons p ON p.id=f.rowid
		      WHERE persons_fts MATCH ? ORDER BY p.popularity DESC LIMIT ?`
		if rows, err := s.querySearch(q, ftsQuery(query), limit); err == nil {
			return rows, nil
		}
	}
	like := "%" + query + "%"
	return s.querySearch(`SELECT id,data FROM persons WHERE name LIKE ? ORDER BY popularity DESC LIMIT ?`, like, limit)
}

// ftsUsable trigram 分词要求至少 3 个字符才能匹配
func ftsUsable(q string) bool {
	return len([]rune(strings.TrimSpace(q))) >= 3
}

// ftsQuery 把用户输入包装成 FTS5 短语查询（双引号内转义内部双引号），做子串匹配
func ftsQuery(q string) string {
	q = strings.TrimSpace(q)
	q = strings.ReplaceAll(q, `"`, `""`)
	return `"` + q + `"`
}

func (s *Store) querySearch(q string, args ...interface{}) ([]SearchRow, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SearchRow
	for rows.Next() {
		var r SearchRow
		var data string
		if err := rows.Scan(&r.ID, &data); err != nil {
			return nil, err
		}
		r.Data = json.RawMessage(data)
		out = append(out, r)
	}
	return out, rows.Err()
}

// FindMovieByIMDb 通过 imdb_id 精确查找
func (s *Store) FindMovieByIMDb(imdbID string) (int64, json.RawMessage, error) {
	var id int64
	var data string
	err := s.db.QueryRow("SELECT id,data FROM movies WHERE imdb_id=? LIMIT 1", imdbID).Scan(&id, &data)
	if err == sql.ErrNoRows {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	return id, json.RawMessage(data), nil
}

// ---------- 海报墙分页浏览 ----------

// BrowseMovies 按 popularity 降序分页
func (s *Store) BrowseMovies(offset, limit int) ([]SearchRow, error) {
	return s.querySearch(`SELECT id,data FROM movies ORDER BY popularity DESC LIMIT ? OFFSET ?`, limit, offset)
}

func (s *Store) BrowseTV(offset, limit int) ([]SearchRow, error) {
	return s.querySearch(`SELECT id,data FROM tv ORDER BY popularity DESC LIMIT ? OFFSET ?`, limit, offset)
}

// ---------- 统计 ----------

// Counts 返回各表条目数
func (s *Store) Counts() (movies, tv, persons int64) {
	s.db.QueryRow("SELECT COUNT(*) FROM movies").Scan(&movies)
	s.db.QueryRow("SELECT COUNT(*) FROM tv").Scan(&tv)
	s.db.QueryRow("SELECT COUNT(*) FROM persons").Scan(&persons)
	return
}

// ---------- KV ----------

func (s *Store) SetKV(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO kv(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func (s *Store) GetKV(key string) (string, error) {
	var v string
	err := s.db.QueryRow("SELECT value FROM kv WHERE key=?", key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}
