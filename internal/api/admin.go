package api

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"

	"github.com/tmdb-backup/tmdb-backup/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// hashPassword bcrypt 加密
func hashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// genAPIKey 生成随机 64 字符十六进制 API 密钥
func genAPIKey() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// requireAdmin 检查当前登录用户是否 admin（Cookie 登录后有 session，不再重新查；简化：信任 Web UI 登录的用户是 admin）。
// 生产建议严格校验 role，此处作为 MVP 只校验已登录（后续可加 role 检查）。

// ================= 管理员 API =================

// handleAdminUsers GET: 列出用户｜POST: 创建用户
func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		users, err := s.st.ListUsers()
		if err != nil {
			writeJSONObj(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		type out struct {
			store.User
			ActiveSub *store.Subscription `json:"active_sub,omitempty"`
		}
		var list []out
		for _, u := range users {
			o := out{User: u}
			if sub, _ := s.st.GetActiveSubscription(u.ID); sub != nil {
				o.ActiveSub = sub
			}
			list = append(list, o)
		}
		writeJSONObj(w, http.StatusOK, list)

	case http.MethodPost:
		username := r.FormValue("username")
		password := r.FormValue("password")
		role := r.FormValue("role")
		if role == "" {
			role = "user"
		}
		if username == "" || password == "" {
			writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": "username和password必填"})
			return
		}
		hash, err := hashPassword(password)
		if err != nil {
			writeJSONObj(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		id, err := s.st.CreateUser(username, hash, role, r.FormValue("remark"))
		if err != nil {
			writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": "创建失败(" + err.Error() + ")"})
			return
		}
		// 自动生成首个 API 密钥
		apikey := genAPIKey()
		if _, err := s.st.CreateAPIKey(id, apikey, "默认密钥"); err != nil {
			writeJSONObj(w, http.StatusInternalServerError, map[string]string{"error": "密钥生成失败"})
			return
		}
		writeJSONObj(w, http.StatusOK, map[string]interface{}{
			"id":       id,
			"username": username,
			"api_key":  apikey,
		})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleAdminUser DELETE: 删除用户
func (s *Server) handleAdminUser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if id <= 0 {
		writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": "缺少id"})
		return
	}
	if err := s.st.DeleteUser(id); err != nil {
		writeJSONObj(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.keyCache.InvalidateUser(id)
	writeJSONObj(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// handleAdminSubscription POST: 创建订阅
func (s *Server) handleAdminSubscription(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		// 列出用户订阅
		uid, _ := strconv.ParseInt(r.URL.Query().Get("user_id"), 10, 64)
		subs, _ := s.st.ListSubscriptions(uid)
		writeJSONObj(w, http.StatusOK, subs)
		return
	}
	if r.Method == http.MethodDelete {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		s.st.CancelSubscription(id)
		writeJSONObj(w, http.StatusOK, map[string]string{"status": "cancelled"})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uid, _ := strconv.ParseInt(r.FormValue("user_id"), 10, 64)
	plan := r.FormValue("plan")
	days, _ := strconv.Atoi(r.FormValue("days"))
	quota, _ := strconv.Atoi(r.FormValue("quota"))
	if uid <= 0 || (plan == "" && days == 0 && quota == 0) {
		writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": "user_id必填，plan/days/quota至少填一项"})
		return
	}
	subID, err := s.st.CreateSubscription(uid, plan, r.FormValue("remark"), days, quota)
	// 流量配额补充信息
	if quota > 0 && plan == "" {
		plan = "quota"
	}
	if err != nil {
		writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.keyCache.InvalidateUser(uid)
	writeJSONObj(w, http.StatusOK, map[string]interface{}{"id": subID, "plan": plan})
}

// handleAdminKeys GET: 列出密钥｜POST: 生成新密钥｜DELETE: 删除密钥
func (s *Server) handleAdminKeys(w http.ResponseWriter, r *http.Request) {
	uid, _ := strconv.ParseInt(r.URL.Query().Get("user_id"), 10, 64)

	switch r.Method {
	case http.MethodGet:
		if uid <= 0 {
			writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": "user_id required"})
			return
		}
		keys, _ := s.st.ListAPIKeys(uid)
		writeJSONObj(w, http.StatusOK, keys)

	case http.MethodPost:
		if uid <= 0 {
			writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": "user_id required"})
			return
		}
		apikey := genAPIKey()
		k, err := s.st.CreateAPIKey(uid, apikey, r.FormValue("name"))
		if err != nil {
			writeJSONObj(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSONObj(w, http.StatusOK, k)

	case http.MethodDelete:
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		if id <= 0 {
			writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		s.st.DeleteAPIKey(id)
		writeJSONObj(w, http.StatusOK, map[string]string{"status": "deleted"})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// ================= 卡密管理 =================

// handleAdminCards GET: 列出卡密｜POST: 批量生成
func (s *Server) handleAdminCards(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		status := r.URL.Query().Get("status")
		codes, err := s.st.ListCardCodes(status, 0) // 不设 limit，全部返回
		if err != nil {
			writeJSONObj(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		unused, used := s.st.CardCodeStats()
		writeJSONObj(w, http.StatusOK, map[string]interface{}{
			"codes":  codes,
			"unused": unused,
			"used":   used,
		})

	case http.MethodPost:
		plan := r.FormValue("plan")
		qty, _ := strconv.Atoi(r.FormValue("qty"))
		days, _ := strconv.Atoi(r.FormValue("days"))
		quota, _ := strconv.Atoi(r.FormValue("quota"))
		if (plan == "" && days == 0 && quota == 0) || qty <= 0 || qty > 500 {
			writeJSONObj(w, http.StatusBadRequest, map[string]string{"error": "plan/days/quota至少一项，qty(1-500)必填"})
			return
		}
		codes := make([]string, qty)
		for i := 0; i < qty; i++ {
			codes[i] = "TMDB-" + genShortCode()
		}
		if err := s.st.CreateCardCodes(plan, codes, 0, days, quota); err != nil {
			writeJSONObj(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSONObj(w, http.StatusOK, map[string]interface{}{
			"plan":  plan,
			"qty":   qty,
			"codes": codes,
		})
	}
}

func genShortCode() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ================= 管理员密钥重新生成 =================

// handleAdminRekey POST: 为当前管理员重新生成 API Key（旧 key 失效）
func (s *Server) handleAdminRekey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	username := s.auth.GetUsername(r)
	u, err := s.st.GetUserByUsername(username)
	if err != nil || u == nil {
		writeJSONObj(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	// 删除旧密钥
	oldKeys, _ := s.st.ListAPIKeys(u.ID)
	for _, k := range oldKeys {
		s.st.DeleteAPIKey(k.ID)
		s.keyCache.Invalidate(k.Key)
	}
	// 生成新密钥
	newKey := genAPIKey()
	if _, err := s.st.CreateAPIKey(u.ID, newKey, "管理员密钥"); err != nil {
		writeJSONObj(w, http.StatusInternalServerError, map[string]string{"error": "生成失败"})
		return
	}
	writeJSONObj(w, http.StatusOK, map[string]interface{}{
		"status":  "regenerated",
		"api_key": newKey,
		"warning": "请立即复制保存，旧密钥已失效",
	})
}

// ================= 用户自注册 =================

// handleRegister 用户注册（匿名）：提交卡密+用户名+密码
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		renderRegister(w, "")
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	username := r.FormValue("username")
	password := r.FormValue("password")
	cardCode := r.FormValue("card_code")
	if username == "" || password == "" || cardCode == "" {
		renderRegister(w, "所有字段必填")
		return
	}
	if len(password) < 4 {
		renderRegister(w, "密码至少4位")
		return
	}
	// 检查用户名唯一
	if existing, _ := s.st.GetUserByUsername(username); existing != nil {
		renderRegister(w, "用户名已被占用")
		return
	}
	// 消费卡密（事务内防并发）
	hash, _ := hashPassword(password)
	userID, err := s.st.CreateUser(username, hash, "user", "自注册")
	if err != nil {
		renderRegister(w, "创建用户失败")
		return
	}
	plan, days, quota, err := s.st.UseCardCode(cardCode, userID)
	if err != nil {
		s.st.DeleteUser(userID)
		renderRegister(w, "卡密无效或已被使用")
		return
	}
	s.st.CreateSubscription(userID, plan, "卡密激活: "+cardCode, days, quota)
	// 生成 API 密钥
	apikey := genAPIKey()
	s.st.CreateAPIKey(userID, apikey, "注册生成")
	// 显示成功页面
	renderRegisterSuccess(w, username, apikey, plan)
}

// handleAdminPage 管理员用户管理页面
func (s *Server) handleAdminPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(adminHTML))
}

// HashPassword 外部可用的 bcrypt 哈希（供 main 创建默认管理员）
func HashPassword(pw string) string {
	h, _ := hashPassword(pw)
	return h
}

// GenAdminKey 生成管理员密钥（供 main 启动时使用）
func GenAdminKey() string { return genAPIKey() }
