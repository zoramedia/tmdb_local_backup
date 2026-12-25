package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/tmdb-backup/tmdb-backup/internal/config"
)

// Auth 管理 Web 界面登录会话（基于 HMAC 签名 cookie，无状态）
type Auth struct {
	cfg    *config.AuthConfig
	secret []byte
}

const cookieName = "tmdb_session"

// NewAuth 创建认证器；未配置 secret 时随机生成
func NewAuth(cfg *config.AuthConfig) *Auth {
	secret := cfg.SessionSecret
	if secret == "" {
		b := make([]byte, 32)
		rand.Read(b)
		secret = hex.EncodeToString(b)
	}
	return &Auth{cfg: cfg, secret: []byte(secret)}
}

// Check 校验用户名密码
func (a *Auth) Check(user, pass string) bool {
	return user == a.cfg.Username && pass == a.cfg.Password
}

// sign 生成会话令牌：exp|username|hmac(exp|username)
func (a *Auth) sign(username string) string {
	exp := time.Now().Add(7 * 24 * time.Hour).Unix()
	payload := fmt.Sprintf("%d|%s", exp, username)
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(payload))
	return fmt.Sprintf("%d|%s|%s", exp, username, hex.EncodeToString(mac.Sum(nil)))
}

// verify 校验令牌有效性，返回 username（空=无效）
func (a *Auth) verify(token string) (string, bool) {
	parts := strings.SplitN(token, "|", 3)
	if len(parts) != 3 {
		return "", false
	}
	var exp int64
	if _, err := fmt.Sscanf(parts[0], "%d", &exp); err != nil {
		return "", false
	}
	if time.Now().Unix() > exp {
		return "", false
	}
	username := parts[1]
	sig := parts[2]
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(fmt.Sprintf("%d|%s", exp, username)))
	expected := hex.EncodeToString(mac.Sum(nil))
	return username, hmac.Equal([]byte(sig), []byte(expected))
}

// SetCookie 登录成功后写入会话 cookie
func (a *Auth) SetCookie(w http.ResponseWriter, username string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    a.sign(username),
		Path:     "/",
		HttpOnly: true,
		MaxAge:   7 * 24 * 3600,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearCookie 登出
func (a *Auth) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
	})
}

// LoggedIn 判断请求是否已登录
func (a *Auth) LoggedIn(r *http.Request) bool {
	ck, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	_, ok := a.verify(ck.Value)
	return ok
}

// GetUsername 返回当前登录用户名（未登录返回空）
func (a *Auth) GetUsername(r *http.Request) string {
	ck, err := r.Cookie(cookieName)
	if err != nil {
		return ""
	}
	username, _ := a.verify(ck.Value)
	return username
}

// RequireLogin 中间件：未登录跳转登录页（HTML）或返回 401（API）
func (a *Auth) RequireLogin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.LoggedIn(r) {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		next(w, r)
	}
}

// RequireLoginAPI 中间件：未登录返回 401 JSON
func (a *Auth) RequireLoginAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.LoggedIn(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"未登录"}`))
			return
		}
		next(w, r)
	}
}
