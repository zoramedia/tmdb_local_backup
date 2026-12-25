package store

import (
	"time"
)

// 队列状态常量
const (
	QueuePending  = 0
	QueueDone     = 1
	QueueFailed   = 2
	QueueNotFound = 3
)

// QueueItem 队列条目
type QueueItem struct {
	Kind string
	ID   int64
	Pop  float64
}

// EnqueueBatch 批量插入待抓取 id（已存在则忽略，保留原有状态）
func (s *Store) EnqueueBatch(items []QueueItem) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO crawl_queue(kind,id,pop,status) VALUES(?,?,?,0)
		ON CONFLICT(kind,id) DO NOTHING`)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, it := range items {
		if _, err := stmt.Exec(it.Kind, it.ID, it.Pop); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// NextPending 取出指定类型下一批待处理条目（按 popularity 降序）
func (s *Store) NextPending(kind string, limit int) ([]QueueItem, error) {
	rows, err := s.db.Query(
		`SELECT id,pop FROM crawl_queue WHERE kind=? AND status=? ORDER BY pop DESC LIMIT ?`,
		kind, QueuePending, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QueueItem
	for rows.Next() {
		it := QueueItem{Kind: kind}
		if err := rows.Scan(&it.ID, &it.Pop); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// MarkQueue 更新队列条目状态
func (s *Store) MarkQueue(kind string, id int64, status int) error {
	_, err := s.db.Exec(`UPDATE crawl_queue SET status=? WHERE kind=? AND id=?`, status, kind, id)
	return err
}

// RequeueChanged 将变更的 id 重置为待处理（强制重抓）。
// 不存在则插入为 pending；存在（无论此前 done/failed/notfound）则重置为 pending。
// 用于增量更新：TMDB changes API 返回的变更 id 需要重新抓取。
func (s *Store) RequeueChanged(kind string, ids []int64) (int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	stmt, err := tx.Prepare(`INSERT INTO crawl_queue(kind,id,pop,status) VALUES(?,?,0,0)
		ON CONFLICT(kind,id) DO UPDATE SET status=0`)
	if err != nil {
		tx.Rollback()
		return 0, err
	}
	defer stmt.Close()
	n := 0
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, err := stmt.Exec(kind, id); err != nil {
			tx.Rollback()
			return 0, err
		}
		n++
	}
	return n, tx.Commit()
}

// EnqueueOne 插入单个 person id（用于 credits 关联发现），已存在忽略
func (s *Store) EnqueueOne(kind string, id int64, pop float64) error {
	_, err := s.db.Exec(`INSERT INTO crawl_queue(kind,id,pop,status) VALUES(?,?,?,0)
		ON CONFLICT(kind,id) DO NOTHING`, kind, id, pop)
	return err
}

// QueueStats 返回某类型的队列统计
func (s *Store) QueueStats(kind string) (pending, done, failed, notfound int64) {
	s.db.QueryRow(`SELECT COUNT(*) FROM crawl_queue WHERE kind=? AND status=0`, kind).Scan(&pending)
	s.db.QueryRow(`SELECT COUNT(*) FROM crawl_queue WHERE kind=? AND status=1`, kind).Scan(&done)
	s.db.QueryRow(`SELECT COUNT(*) FROM crawl_queue WHERE kind=? AND status=2`, kind).Scan(&failed)
	s.db.QueryRow(`SELECT COUNT(*) FROM crawl_queue WHERE kind=? AND status=3`, kind).Scan(&notfound)
	return
}

// SetCrawlState 记录某类型 export 处理状态
func (s *Store) SetCrawlState(key, exportDate string, total int64) error {
	_, err := s.db.Exec(`INSERT INTO crawl_state(key,total,export_date,updated_at)
		VALUES(?,?,?,?)
		ON CONFLICT(key) DO UPDATE SET total=excluded.total, export_date=excluded.export_date, updated_at=excluded.updated_at`,
		key, total, exportDate, time.Now().Unix())
	return err
}

// GetExportDate 返回已记录的 export 日期
func (s *Store) GetExportDate(key string) (string, error) {
	var d string
	err := s.db.QueryRow(`SELECT export_date FROM crawl_state WHERE key=?`, key).Scan(&d)
	if err != nil {
		return "", nil
	}
	return d, nil
}
