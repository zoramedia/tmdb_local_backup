package store

import (
	"fmt"
	"time"
)

// ---------- 用户 ----------

type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	Remark       string `json:"remark"`
	CreatedAt    int64  `json:"created_at"`
}

// CreateUser 创建用户，返回 id。用户名重复返回错误。
func (s *Store) CreateUser(username, passwordHash, role, remark string) (int64, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(
		`INSERT INTO users(username,password_hash,role,remark,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		username, passwordHash, role, remark, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GetUserByUsername 按用户名查用户。不存在返回 nil。
func (s *Store) GetUserByUsername(username string) (*User, error) {
	var u User
	err := s.db.QueryRow(
		`SELECT id,username,password_hash,role,remark,created_at FROM users WHERE username=?`,
		username).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.Remark, &u.CreatedAt)
	if err != nil {
		return nil, nil // not found is nil, nil
	}
	return &u, nil
}

// GetUser 按 id 查用户
func (s *Store) GetUser(id int64) (*User, error) {
	var u User
	err := s.db.QueryRow(
		`SELECT id,username,password_hash,role,remark,created_at FROM users WHERE id=?`,
		id).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.Remark, &u.CreatedAt)
	if err != nil {
		return nil, nil
	}
	return &u, nil
}

// ListUsers 列出所有用户
func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT id,username,password_hash,role,remark,created_at FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.Remark, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// DeleteUser 删除用户（级联删订阅+密钥）
func (s *Store) DeleteUser(id int64) error {
	_, err := s.db.Exec(`DELETE FROM users WHERE id=?`, id)
	return err
}

// UpdateUserPassword 改密码
func (s *Store) UpdateUserPassword(id int64, hash string) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(`UPDATE users SET password_hash=?, updated_at=? WHERE id=?`, hash, now, id)
	return err
}

// ---------- 订阅 ----------

type Subscription struct {
	ID         int64  `json:"id"`
	UserID     int64  `json:"user_id"`
	Plan       string `json:"plan"`
	StartDate  int64  `json:"start_date"`
	EndDate    int64  `json:"end_date"`
	Status     string `json:"status"`
	Remark     string `json:"remark"`
	QuotaTotal int    `json:"quota_total"`
	QuotaUsed  int    `json:"quota_used"`
}

// PlanDays 返回套餐天数
func PlanDays(plan string) int {
	switch plan {
	case "monthly":
		return 30
	case "quarterly":
		return 90
	case "semi_annual":
		return 180
	case "annual":
		return 365
	case "five_year":
		return 1825
	default:
		return 0
	}
}

// CreateSubscription 创建订阅。days>0 时用自定义天数；quota>0 时启用流量模式。
func (s *Store) CreateSubscription(userID int64, plan, remark string, days int, quota int) (int64, error) {
	now := time.Now().Unix()
	var endDate int64
	if days > 0 {
		endDate = now + int64(days)*86400
		if plan == "" || plan == "custom" {
			plan = "custom"
		}
	} else if quota > 0 {
		// 流量模式：给10年有效期作为兜底
		endDate = now + 3650*86400
		if plan == "" {
			plan = "quota"
		}
	} else {
		d := PlanDays(plan)
		if d == 0 {
			return 0, fmt.Errorf("未知套餐: %s", plan)
		}
		endDate = now + int64(d)*86400
	}
	res, err := s.db.Exec(
		`INSERT INTO subscriptions(user_id,plan,start_date,end_date,status,remark,quota_total,quota_used,created_at,updated_at)
		 VALUES(?,?,?,?,'active',?,?,0,?,?)`,
		userID, plan, now, endDate, remark, quota, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListSubscriptions 列出某用户所有订阅
func (s *Store) ListSubscriptions(userID int64) ([]Subscription, error) {
	rows, err := s.db.Query(
		`SELECT id,user_id,plan,start_date,end_date,status,remark,quota_total,quota_used FROM subscriptions WHERE user_id=? ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subscription
	for rows.Next() {
		var sub Subscription
		if err := rows.Scan(&sub.ID, &sub.UserID, &sub.Plan, &sub.StartDate, &sub.EndDate, &sub.Status, &sub.Remark, &sub.QuotaTotal, &sub.QuotaUsed); err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

// GetActiveSubscription 返回用户当前有效订阅（end_date >= now 且 status='active'）。无则 nil。
func (s *Store) GetActiveSubscription(userID int64) (*Subscription, error) {
	var sub Subscription
	err := s.db.QueryRow(
		`SELECT id,user_id,plan,start_date,end_date,status,remark,quota_total,quota_used FROM subscriptions
		 WHERE user_id=? AND status='active' AND end_date>=? ORDER BY end_date DESC LIMIT 1`,
		userID, time.Now().Unix()).Scan(&sub.ID, &sub.UserID, &sub.Plan, &sub.StartDate, &sub.EndDate, &sub.Status, &sub.Remark, &sub.QuotaTotal, &sub.QuotaUsed)
	if err != nil {
		return nil, nil
	}
	return &sub, nil
}

// CancelSubscription 取消订阅
func (s *Store) CancelSubscription(id int64) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(`UPDATE subscriptions SET status='cancelled', updated_at=? WHERE id=?`, now, id)
	return err
}

// ExpireSubscriptions 将所有过期订阅标记 expired（返回本次到期条数，供定时任务）
func (s *Store) ExpireSubscriptions() (int64, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(
		`UPDATE subscriptions SET status='expired' WHERE status='active' AND end_date<?`, now)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---------- API 密钥 ----------

type APIKey struct {
	ID              int64  `json:"id"`
	UserID          int64  `json:"user_id"`
	Key             string `json:"key"`
	Name            string `json:"name"`
	CreatedAt       int64  `json:"created_at"`
	LastValidatedAt int64  `json:"last_validated_at"`
}

// CreateAPIKey 为用户创建密钥，返回完整密钥信息
func (s *Store) CreateAPIKey(userID int64, key, name string) (*APIKey, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(
		`INSERT INTO api_keys(user_id,key,name,created_at) VALUES(?,?,?,?)`,
		userID, key, name, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &APIKey{ID: id, UserID: userID, Key: key, Name: name, CreatedAt: now}, nil
}

// ListAPIKeys 列出某用户所有密钥
func (s *Store) ListAPIKeys(userID int64) ([]APIKey, error) {
	rows, err := s.db.Query(
		`SELECT id,user_id,key,name,created_at,last_validated_at FROM api_keys WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.UserID, &k.Key, &k.Name, &k.CreatedAt, &k.LastValidatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// DeleteAPIKey 删除密钥
func (s *Store) DeleteAPIKey(id int64) error {
	_, err := s.db.Exec(`DELETE FROM api_keys WHERE id=?`, id)
	return err
}

// GetAPIKey 通过密钥值查找（含用户信息，用于鉴权）
func (s *Store) GetAPIKey(key string) (*APIKey, error) {
	var k APIKey
	err := s.db.QueryRow(
		`SELECT id,user_id,key,name,created_at,last_validated_at FROM api_keys WHERE key=?`, key).Scan(
		&k.ID, &k.UserID, &k.Key, &k.Name, &k.CreatedAt, &k.LastValidatedAt)
	if err != nil {
		return nil, nil
	}
	return &k, nil
}

// TouchAPIKey 更新密钥最后使用时间
func (s *Store) TouchAPIKey(key string) {
	s.db.Exec(`UPDATE api_keys SET last_validated_at=? WHERE key=?`, time.Now().Unix(), key)
}

// ---------- 卡密 ----------

type CardCode struct {
	ID        int64  `json:"id"`
	Code      string `json:"code"`
	Plan      string `json:"plan"`
	Status    string `json:"status"`
	UsedBy    *int64 `json:"used_by"`
	UsedAt    *int64 `json:"used_at"`
	Days      int    `json:"days"`
	Quota     int    `json:"quota"`
	CreatedAt int64  `json:"created_at"`
	CreatedBy int64  `json:"created_by"`
}

// CreateCardCodes 批量生成卡密
func (s *Store) CreateCardCodes(plan string, codes []string, createdBy int64, days, quota int) error {
	if quota > 0 {
		plan = "流量套餐"
	}
	if days > 0 && plan == "" {
		plan = "custom"
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO card_codes(code,plan,days,quota,created_at,created_by) VALUES(?,?,?,?,?,?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()
	now := time.Now().Unix()
	for _, c := range codes {
		if _, err := stmt.Exec(c, plan, days, quota, now, createdBy); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// ListCardCodes 列出卡密（可按 status 过滤）
func (s *Store) ListCardCodes(status string, limit int) ([]CardCode, error) {
	q := `SELECT id,code,plan,status,used_by,used_at,days,quota,created_at,created_by FROM card_codes`
	var args []interface{}
	if status != "" {
		q += ` WHERE status=?`
		args = append(args, status)
	}
	q += ` ORDER BY id DESC`
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CardCode
	for rows.Next() {
		var c CardCode
		if err := rows.Scan(&c.ID, &c.Code, &c.Plan, &c.Status, &c.UsedBy, &c.UsedAt, &c.Days, &c.Quota, &c.CreatedAt, &c.CreatedBy); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UseCardCode 消费卡密：返回 plan, days, quota
func (s *Store) UseCardCode(code string, userID int64) (string, int, int, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", 0, 0, err
	}
	defer tx.Rollback()

	var plan string
	var days, quota int
	err = tx.QueryRow(`SELECT plan,days,quota FROM card_codes WHERE code=? AND status='unused'`, code).Scan(&plan, &days, &quota)
	if err != nil {
		return "", 0, 0, err
	}
	now := time.Now().Unix()
	_, err = tx.Exec(`UPDATE card_codes SET status='used', used_by=?, used_at=? WHERE code=?`, userID, now, code)
	if err != nil {
		return "", 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return "", 0, 0, err
	}
	return plan, days, quota, nil
}

// QuotaConsume 流量订阅消费一次调用（原子 UPDATE）。返回 (剩余, ok)，ok=false=配额耗尽。
func (s *Store) QuotaConsume(subID int64) (int, bool) {
	res, err := s.db.Exec(
		`UPDATE subscriptions SET quota_used=quota_used+1 WHERE id=? AND quota_total>0 AND quota_used<quota_total`, subID)
	if err != nil {
		return 0, false
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return 0, false
	}
	var used int
	s.db.QueryRow(`SELECT quota_used FROM subscriptions WHERE id=?`, subID).Scan(&used)
	return used, true
}

// CardCodeStats 统计未用/已用数量
func (s *Store) CardCodeStats() (unused, used int64) {
	s.db.QueryRow(`SELECT COUNT(*) FROM card_codes WHERE status='unused'`).Scan(&unused)
	s.db.QueryRow(`SELECT COUNT(*) FROM card_codes WHERE status='used'`).Scan(&used)
	return
}
