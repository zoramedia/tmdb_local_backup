package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/tmdb-backup/tmdb-backup/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// ================= 认证页面 =================

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		user := r.FormValue("username")
		pass := r.FormValue("password")
		// 先试 config admin
		if s.auth.Check(user, pass) {
			s.auth.SetCookie(w, user)
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		// 再试 users 表（注册用户）
		if dbUser, err := s.st.GetUserByUsername(user); err == nil && dbUser != nil {
			if bcrypt.CompareHashAndPassword([]byte(dbUser.PasswordHash), []byte(pass)) == nil {
				s.auth.SetCookie(w, user)
				if dbUser.Role == "admin" {
					http.Redirect(w, r, "/", http.StatusFound)
				} else {
					http.Redirect(w, r, "/dashboard", http.StatusFound)
				}
				return
			}
		}
		w.WriteHeader(http.StatusUnauthorized)
		renderLogin(w, "用户名或密码错误")
		return
	}
	if s.auth.LoggedIn(r) {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	renderLogin(w, "")
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.ClearCookie(w)
	http.Redirect(w, r, "/login", http.StatusFound)
}

// ================= 页面 =================

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(indexHTML))
}

func (s *Server) handleDetailPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(detailHTML))
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(dashboardHTML))
}

// handleLicenseInfo 返回当前许可信息供前端判断版本
func (s *Server) handleLicenseInfo(w http.ResponseWriter, r *http.Request) {
	edition, expireDate := s.cfg.LicenseInfo()
	writeJSONObj(w, http.StatusOK, map[string]interface{}{
		"edition":     edition,
		"expire_date": expireDate,
		"is_ultimate": s.cfg.IsUltimate(),
	})
}

// handleMyInfo 返回当前登录用户的信息（API密钥+订阅）
func (s *Server) handleMyInfo(w http.ResponseWriter, r *http.Request) {
	username := s.auth.GetUsername(r)
	if username == "" {
		writeJSONObj(w, http.StatusUnauthorized, map[string]string{"error": "未登录"})
		return
	}
	u, err := s.st.GetUserByUsername(username)
	if err != nil || u == nil {
		writeJSONObj(w, http.StatusNotFound, map[string]string{"error": "用户不存在"})
		return
	}
	keys, _ := s.st.ListAPIKeys(u.ID)
	sub, _ := s.st.GetActiveSubscription(u.ID)
	subs, _ := s.st.ListSubscriptions(u.ID)
	writeJSONObj(w, http.StatusOK, map[string]interface{}{
		"username":      u.Username,
		"role":          u.Role,
		"created_at":    u.CreatedAt,
		"api_keys":      keys,
		"active_sub":    sub,
		"subscriptions": subs,
	})
}

// ================= 管理 API =================

// handleAPIStats 数据库统计 + 爬取进度
func (s *Server) handleAPIStats(w http.ResponseWriter, r *http.Request) {
	movies, tv, persons := s.st.Counts()
	resp := map[string]interface{}{
		"counts": map[string]int64{"movies": movies, "tv": tv, "persons": persons},
		"progress": s.crawler.Progress(),
		"running":  s.crawler.IsRunning(),
	}
	writeJSONObj(w, http.StatusOK, resp)
}

// handleAPISearch 搜索（供海报墙搜索框）
func (s *Server) handleAPISearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	kind := r.URL.Query().Get("type")
	if kind == "" {
		kind = "movie"
	}
	if q == "" {
		writeJSONObj(w, http.StatusOK, map[string]interface{}{"results": []interface{}{}})
		return
	}
	var results []map[string]interface{}
	switch kind {
	case "tv":
		rs, _ := s.st.SearchTV(q, 0, 60)
		results = toCards(rs, "tv")
	case "person":
		rs, _ := s.st.SearchPersons(q, 60)
		results = toCards(rs, "person")
	default:
		rs, _ := s.st.SearchMovies(q, 0, 60)
		results = toCards(rs, "movie")
	}
	writeJSONObj(w, http.StatusOK, map[string]interface{}{"results": results})
}

// handleAPIBrowse 海报墙分页浏览
func (s *Server) handleAPIBrowse(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("type")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const perPage = 40
	offset := (page - 1) * perPage

	var results []map[string]interface{}
	if kind == "tv" {
		rs, _ := s.st.BrowseTV(offset, perPage)
		results = toCards(rs, "tv")
	} else {
		rs, _ := s.st.BrowseMovies(offset, perPage)
		results = toCards(rs, "movie")
	}
	writeJSONObj(w, http.StatusOK, map[string]interface{}{"results": results, "page": page})
}

// handleAPIDetail 返回单条完整 detail JSON（详情页用）
func (s *Server) handleAPIDetail(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("type")
	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	var data json.RawMessage
	switch kind {
	case "tv":
		data, _ = s.st.GetTV(id)
	case "person":
		data, _ = s.st.GetPerson(id)
	default:
		data, _ = s.st.GetMovie(id)
	}
	if data == nil {
		// 回源
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		var body []byte
		switch kind {
		case "tv":
			body, _, _ = s.client.TVDetail(ctx, id)
		case "person":
			body, _, _ = s.client.PersonDetail(ctx, id)
		default:
			body, _, _ = s.client.MovieDetail(ctx, id)
		}
		if body != nil {
			s.backfill(kind, id, body)
			writeJSON(w, http.StatusOK, body)
			return
		}
		writeError(w, http.StatusNotFound, "未找到")
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// handleAPISeason 返回某剧集某季逐集详情（详情页展开季用），本地未命中回源回填
func (s *Server) handleAPISeason(w http.ResponseWriter, r *http.Request) {
	tvID, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	seasonNum, _ := strconv.Atoi(r.URL.Query().Get("season"))
	if data, _ := s.st.GetTVSeason(tvID, seasonNum); data != nil {
		writeJSON(w, http.StatusOK, data)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	body, code, err := s.client.TVSeasonDetail(ctx, tvID, seasonNum)
	if err != nil || code != 200 {
		writeError(w, http.StatusNotFound, "未找到该季")
		return
	}
	s.st.UpsertTVSeason(tvID, seasonNum, body)
	writeJSON(w, http.StatusOK, body)
}

// handleCrawlStart 手动触发预爬（后台异步）
func (s *Server) handleCrawlStart(w http.ResponseWriter, r *http.Request) {
	if s.crawler.IsRunning() {
		writeJSONObj(w, http.StatusOK, map[string]string{"status": "already_running"})
		return
	}
	kindsParam := r.URL.Query().Get("kinds")
	kinds := []string{"movie", "tv"}
	if kindsParam != "" {
		kinds = splitComma(kindsParam)
	}
	go func() {
		s.crawler.Run(context.Background(), kinds)
	}()
	writeJSONObj(w, http.StatusOK, map[string]interface{}{"status": "started", "kinds": kinds})
}

// handleCrawlDrain 仅消费现有队列（不加载 export），用于 person 等已从 credits 发现入队的类型
func (s *Server) handleCrawlDrain(w http.ResponseWriter, r *http.Request) {
	if s.crawler.IsRunning() {
		writeJSONObj(w, http.StatusOK, map[string]string{"status": "already_running"})
		return
	}
	k := r.URL.Query().Get("kind")
	if k == "" {
		k = "person"
	}
	go func() {
		s.crawler.DrainOnly(context.Background(), []string{k})
	}()
	writeJSONObj(w, http.StatusOK, map[string]interface{}{"status": "started", "kind": k})
}

// toCards 从 detail JSON 提取海报墙卡片字段
func toCards(rows []store.SearchRow, kind string) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		var m map[string]json.RawMessage
		if json.Unmarshal(r.Data, &m) != nil {
			continue
		}
		card := map[string]interface{}{
			"id":   r.ID,
			"type": kind,
		}
		switch kind {
		case "tv":
			card["title"] = js(m, "name")
			card["date"] = js(m, "first_air_date")
			card["poster_path"] = js(m, "poster_path")
		case "person":
			card["title"] = js(m, "name")
			card["poster_path"] = js(m, "profile_path")
		default:
			card["title"] = js(m, "title")
			card["date"] = js(m, "release_date")
			card["poster_path"] = js(m, "poster_path")
		}
		card["vote_average"] = jf(m, "vote_average")
		out = append(out, card)
	}
	return out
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
