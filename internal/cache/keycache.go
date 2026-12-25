package cache

import (
	"sync"
	"time"

	"github.com/tmdb-backup/tmdb-backup/internal/store"
)

// entry 单条缓存
type entry struct {
	valid  bool
	userID int64
	exp    time.Time // 过期时间(绝对)
}

// KeyCache API 密钥校验缓存（内存，定时 TTL 淘汰）
type KeyCache struct {
	st   *store.Store
	ttl  time.Duration
	mu   sync.RWMutex
	m    map[string]*entry

	stopCh chan struct{}
}

// NewKeyCache 创建缓存。ttl 为缓存有效期（如 1h）。
func NewKeyCache(st *store.Store, ttl time.Duration) *KeyCache {
	if ttl <= 0 {
		ttl = 1 * time.Hour
	}
	c := &KeyCache{
		st:    st,
		ttl:   ttl,
		m:     make(map[string]*entry),
		stopCh: make(chan struct{}),
	}
	go c.cleanLoop()
	return c
}

// Stop 停止清理协程
func (c *KeyCache) Stop() { close(c.stopCh) }

// Validate 校验 API 密钥是否有效。返回 (valid, userID)。
// 缓存命中直接返回；未命中查 DB 并存缓存。
func (c *KeyCache) Validate(key string) (bool, int64) {
	if key == "" {
		return false, 0
	}

	c.mu.RLock()
	if e, ok := c.m[key]; ok && time.Now().Before(e.exp) {
		valid, uid := e.valid, e.userID
		c.mu.RUnlock()
		return valid, uid
	}
	c.mu.RUnlock()

	// 缓存未命中或过期，查 DB
	valid, uid := c.checkDB(key)

	c.mu.Lock()
	c.m[key] = &entry{valid: valid, userID: uid, exp: time.Now().Add(c.ttl)}
	c.mu.Unlock()

	return valid, uid
}

// Invalidate 使某密钥缓存失效（管理员删密钥/改订阅后调用）
func (c *KeyCache) Invalidate(key string) {
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

// InvalidateUser 使某用户所有密钥缓存失效
func (c *KeyCache) InvalidateUser(userID int64) {
	c.mu.Lock()
	for k, v := range c.m {
		if v.userID == userID {
			delete(c.m, k)
		}
	}
	c.mu.Unlock()
}

func (c *KeyCache) checkDB(key string) (bool, int64) {
	ak, err := c.st.GetAPIKey(key)
	if err != nil || ak == nil {
		return false, 0
	}
	c.st.TouchAPIKey(key)

	// 管理员密钥始终有效
	user, err := c.st.GetUser(ak.UserID)
	if err != nil || user == nil {
		return false, 0
	}
	if user.Role == "admin" {
		return true, ak.UserID
	}

	// 普通用户需有效订阅
	sub, _ := c.st.GetActiveSubscription(ak.UserID)
	if sub == nil {
		return false, 0
	}
	// 流量模式：消费一次配额
	if sub.QuotaTotal > 0 {
		if _, ok := c.st.QuotaConsume(sub.ID); !ok {
			c.st.ExpireSubscriptions()
			return false, 0
		}
		return true, ak.UserID
	}
	// 时间模式：校验到期
	if time.Now().Unix() > sub.EndDate {
		c.st.ExpireSubscriptions()
		return false, 0
	}
	return true, ak.UserID
}

func (c *KeyCache) cleanLoop() {
	tick := time.NewTicker(c.ttl / 2)
	defer tick.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-tick.C:
			c.clean()
		}
	}
}

func (c *KeyCache) clean() {
	c.mu.Lock()
	now := time.Now()
	for k, v := range c.m {
		if now.After(v.exp) {
			delete(c.m, k)
		}
	}
	c.mu.Unlock()
}
