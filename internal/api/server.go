package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tmdb-backup/tmdb-backup/internal/cache"
	"github.com/tmdb-backup/tmdb-backup/internal/config"
	"github.com/tmdb-backup/tmdb-backup/internal/crawler"
	"github.com/tmdb-backup/tmdb-backup/internal/store"
	"github.com/tmdb-backup/tmdb-backup/internal/tmdb"
	"go.uber.org/zap"
)

// Server HTTP 服务
type Server struct {
	cfg      *config.Config
	st       *store.Store
	client   *tmdb.Client
	crawler  *crawler.Crawler
	auth     *Auth
	keyCache *cache.KeyCache
	logger   *zap.SugaredLogger
	imgHTTP  *http.Client
}

// NewServer 构造服务
func NewServer(cfg *config.Config, st *store.Store, client *tmdb.Client, cr *crawler.Crawler, keyCache *cache.KeyCache, logger *zap.SugaredLogger) *Server {
	return &Server{
		cfg:      cfg,
		st:       st,
		client:   client,
		crawler:  cr,
		auth:     NewAuth(&cfg.Auth),
		keyCache: keyCache,
		logger:   logger,
		imgHTTP:  &http.Client{Timeout: 30 * time.Second},
	}
}

// Handler 返回配置好的路由
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// ===== 密钥校验：匿名 TMDB 兼容 API =====
	mux.HandleFunc("/3/", s.apiKeyCheck(s.handleTMDB))
	// ===== 匿名：图片代理 =====
	mux.HandleFunc("/t/p/", s.handleImage)

	// ===== 认证相关 =====
	mux.HandleFunc("/login", s.handleLogin)
	mux.HandleFunc("/logout", s.handleLogout)
	mux.HandleFunc("/register", s.requireUltimate(s.handleRegister))

	// ===== 需登录：Web UI =====
	mux.HandleFunc("/", s.auth.RequireLogin(s.handleIndex))
	mux.HandleFunc("/detail", s.auth.RequireLogin(s.handleDetailPage))
	mux.HandleFunc("/dashboard", s.auth.RequireLogin(s.handleDashboard))

	// ===== 需登录：管理 API =====
	mux.HandleFunc("/api/search", s.auth.RequireLoginAPI(s.handleAPISearch))
	mux.HandleFunc("/api/browse", s.auth.RequireLoginAPI(s.handleAPIBrowse))
	mux.HandleFunc("/api/stats", s.auth.RequireLoginAPI(s.handleAPIStats))
	mux.HandleFunc("/api/crawl/start", s.auth.RequireLoginAPI(s.handleCrawlStart))
	mux.HandleFunc("/api/crawl/drain", s.auth.RequireLoginAPI(s.handleCrawlDrain))
	mux.HandleFunc("/api/detail", s.auth.RequireLoginAPI(s.handleAPIDetail))
	mux.HandleFunc("/api/season", s.auth.RequireLoginAPI(s.handleAPISeason))
	mux.HandleFunc("/api/myinfo", s.auth.RequireLoginAPI(s.handleMyInfo))
	mux.HandleFunc("/api/license", s.handleLicenseInfo) // 匿名(登录页JS需在未登录时查版本)

	// ===== 管理员：用户与订阅管理（仅 admin 角色可操作） =====
	mux.HandleFunc("/api/admin/users", s.requireAdminAPI(s.requireUltimate(s.handleAdminUsers)))
	mux.HandleFunc("/api/admin/user", s.requireAdminAPI(s.requireUltimate(s.handleAdminUser)))
	mux.HandleFunc("/api/admin/subscription", s.requireAdminAPI(s.requireUltimate(s.handleAdminSubscription)))
	mux.HandleFunc("/api/admin/keys", s.requireAdminAPI(s.requireUltimate(s.handleAdminKeys)))
	mux.HandleFunc("/api/admin/cards", s.requireAdminAPI(s.requireUltimate(s.handleAdminCards)))
	mux.HandleFunc("/api/admin/rekey", s.requireAdminAPI(s.handleAdminRekey))
	mux.HandleFunc("/admin/users", s.requireAdminPage(s.requireUltimate(s.handleAdminPage)))

	return logMiddleware(s.logger, mux)
}

func logMiddleware(logger *zap.SugaredLogger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		logger.Debugf("%s %s %v", r.Method, r.URL.Path, time.Since(start))
	})
}

// ================= TMDB 兼容 API =================

// apiKeyCheck 校验 API 密钥中间件，应用于 /3/* 匿名接口
func (s *Server) apiKeyCheck(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Query().Get("api_key")
		valid, _ := s.keyCache.Validate(key)
		if !valid {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"status_code":7,"status_message":"Invalid API key: You must be granted a valid key.","success":false}`))
			return
		}
		next(w, r)
	}
}

// requireAdminPage 管理员页面中间件（非 admin 跳转 403）
func (s *Server) requireAdminPage(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.LoggedIn(r) {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		u, _ := s.st.GetUserByUsername(s.auth.GetUsername(r))
		if u == nil || u.Role != "admin" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte("<h1>403 Forbidden</h1><p>仅管理员可访问</p><a href='/'>返回</a>"))
			return
		}
		next(w, r)
	}
}

// requireAdminAPI 管理员 API 中间件（非 admin 返回 403 JSON）
func (s *Server) requireAdminAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.LoggedIn(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"未登录"}`))
			return
		}
		u, _ := s.st.GetUserByUsername(s.auth.GetUsername(r))
		if u == nil || u.Role != "admin" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error":"仅管理员可操作"}`))
			return
		}
		next(w, r)
	}
}

// requireUltimate 旗舰版专用中间件（个人版返回 402）
func (s *Server) requireUltimate(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.cfg.IsUltimate() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusPaymentRequired)
			w.Write([]byte(`{"error":"此功能需要旗舰版许可证","upgrade":true}`))
			return
		}
		next(w, r)
	}
}

// handleTMDB 处理 /3/* ：本地命中直接返回，未命中回源 TMDB 并回填
func (s *Server) handleTMDB(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path // e.g. /3/movie/550
	parts := strings.Split(strings.Trim(path, "/"), "/")
	// parts[0]="3"

	switch {
	case len(parts) >= 3 && parts[1] == "movie" && isNumeric(parts[2]) && len(parts) == 3:
		s.serveDetail(w, r, "movie", parts[2])
	case len(parts) >= 3 && parts[1] == "tv" && isNumeric(parts[2]) && len(parts) == 3:
		s.serveDetail(w, r, "tv", parts[2])
	case len(parts) == 5 && parts[1] == "tv" && isNumeric(parts[2]) && parts[3] == "season" && isNumeric(parts[4]):
		s.serveSeason(w, r, parts[2], parts[4])
	case len(parts) >= 3 && parts[1] == "person" && isNumeric(parts[2]) && len(parts) == 3:
		s.serveDetail(w, r, "person", parts[2])
	case len(parts) >= 3 && parts[1] == "search":
		s.serveSearch(w, r, parts[2])
	case len(parts) >= 3 && parts[1] == "find":
		s.serveFind(w, r, parts[2])
	case len(parts) == 2 && parts[1] == "configuration":
		s.serveConfiguration(w, r)
	default:
		// 其它端点（credits/images/season 等子路径）直接透传回源
		s.proxyPassthrough(w, r)
	}
}

// serveDetail 电影/剧集/人物详情：本地优先，未命中回源并存库
func (s *Server) serveDetail(w http.ResponseWriter, r *http.Request, kind, idStr string) {
	id, _ := strconv.ParseInt(idStr, 10, 64)

	var data json.RawMessage
	switch kind {
	case "movie":
		data, _ = s.st.GetMovie(id)
	case "tv":
		data, _ = s.st.GetTV(id)
	case "person":
		data, _ = s.st.GetPerson(id)
	}

	if data != nil {
		w.Header().Set("X-Cache", "HIT")
		writeJSON(w, http.StatusOK, data)
		return
	}

	// 未命中，回源
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	var body []byte
	var code int
	var err error
	switch kind {
	case "movie":
		body, code, err = s.client.MovieDetail(ctx, id)
	case "tv":
		body, code, err = s.client.TVDetail(ctx, id)
	case "person":
		body, code, err = s.client.PersonDetail(ctx, id)
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if code == 404 {
		writeJSON(w, 404, body)
		return
	}
	// 回填存库
	s.backfill(kind, id, body)
	w.Header().Set("X-Cache", "MISS")
	writeJSON(w, http.StatusOK, body)
}

// serveSeason 处理 /3/tv/{id}/season/{n}：本地命中直返，未命中回源并回填
func (s *Server) serveSeason(w http.ResponseWriter, r *http.Request, tvStr, seasonStr string) {
	tvID, _ := strconv.ParseInt(tvStr, 10, 64)
	seasonNum, _ := strconv.Atoi(seasonStr)

	if data, _ := s.st.GetTVSeason(tvID, seasonNum); data != nil {
		w.Header().Set("X-Cache", "HIT")
		writeJSON(w, http.StatusOK, data)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	body, code, err := s.client.TVSeasonDetail(ctx, tvID, seasonNum)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if code == 404 {
		writeJSON(w, 404, body)
		return
	}
	s.st.UpsertTVSeason(tvID, seasonNum, body)
	w.Header().Set("X-Cache", "MISS")
	writeJSON(w, http.StatusOK, body)
}

// backfill 将回源结果写入本地库
func (s *Server) backfill(kind string, id int64, data []byte) {
	var m map[string]json.RawMessage
	if json.Unmarshal(data, &m) != nil {
		return
	}
	pop := jf(m, "popularity")
	switch kind {
	case "movie":
		s.st.UpsertMovie(store.MovieIndex{
			ID: id, Title: js(m, "title"), OriginalTitle: js(m, "original_title"),
			ReleaseDate: js(m, "release_date"), Year: yr(js(m, "release_date")),
			Popularity: pop, VoteAverage: jf(m, "vote_average"),
			IMDbID: js(m, "imdb_id"), PosterPath: js(m, "poster_path"),
		}, data)
	case "tv":
		s.st.UpsertTV(store.TVIndex{
			ID: id, Name: js(m, "name"), OriginalName: js(m, "original_name"),
			FirstAirDate: js(m, "first_air_date"), Year: yr(js(m, "first_air_date")),
			Popularity: pop, VoteAverage: jf(m, "vote_average"), PosterPath: js(m, "poster_path"),
		}, data)
	case "person":
		s.st.UpsertPerson(store.PersonIndex{
			ID: id, Name: js(m, "name"), Popularity: pop, ProfilePath: js(m, "profile_path"),
		}, data)
	}
	s.st.MarkQueue(kind, id, store.QueueDone)
}

// serveSearch 兼容 /3/search/{movie|tv|person|multi}
func (s *Server) serveSearch(w http.ResponseWriter, r *http.Request, kind string) {
	q := r.URL.Query().Get("query")
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	if year == 0 {
		year, _ = strconv.Atoi(r.URL.Query().Get("first_air_date_year"))
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const perPage = 20

	if q == "" {
		writeError(w, http.StatusBadRequest, "缺少 query 参数")
		return
	}

	var rows []store.SearchRow
	switch kind {
	case "movie":
		rows, _ = s.st.SearchMovies(q, year, 200)
	case "tv":
		rows, _ = s.st.SearchTV(q, year, 200)
	case "person":
		rows, _ = s.st.SearchPersons(q, 200)
	case "multi":
		m, _ := s.st.SearchMovies(q, year, 100)
		t, _ := s.st.SearchTV(q, year, 100)
		rows = append(m, t...)
	}

	// 本地无结果 → 回源搜索透传
	if len(rows) == 0 {
		s.proxyPassthrough(w, r)
		return
	}

	results := buildSearchResults(rows, kind)
	total := len(results)
	startIdx := (page - 1) * perPage
	endIdx := startIdx + perPage
	if startIdx > total {
		startIdx = total
	}
	if endIdx > total {
		endIdx = total
	}

	resp := map[string]interface{}{
		"page":          page,
		"results":       results[startIdx:endIdx],
		"total_results": total,
		"total_pages":   (total + perPage - 1) / perPage,
	}
	w.Header().Set("X-Cache", "HIT")
	writeJSONObj(w, http.StatusOK, resp)
}

// buildSearchResults 从存储的 detail JSON 抽取搜索结果字段
func buildSearchResults(rows []store.SearchRow, kind string) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		var m map[string]interface{}
		if json.Unmarshal(r.Data, &m) != nil {
			continue
		}
		if kind == "multi" {
			if _, ok := m["title"]; ok {
				m["media_type"] = "movie"
			} else {
				m["media_type"] = "tv"
			}
		}
		out = append(out, m)
	}
	return out
}

// serveFind 兼容 /3/find/{external_id}?external_source=imdb_id
func (s *Server) serveFind(w http.ResponseWriter, r *http.Request, externalID string) {
	src := r.URL.Query().Get("external_source")
	if src == "imdb_id" {
		if id, data, _ := s.st.FindMovieByIMDb(externalID); id > 0 {
			var m map[string]interface{}
			json.Unmarshal(data, &m)
			resp := map[string]interface{}{
				"movie_results":      []map[string]interface{}{m},
				"tv_results":         []interface{}{},
				"person_results":     []interface{}{},
				"tv_episode_results": []interface{}{},
				"tv_season_results":  []interface{}{},
			}
			w.Header().Set("X-Cache", "HIT")
			writeJSONObj(w, http.StatusOK, resp)
			return
		}
	}
	s.proxyPassthrough(w, r)
}

// serveConfiguration 返回 configuration（缓存）
func (s *Server) serveConfiguration(w http.ResponseWriter, r *http.Request) {
	if cached, _ := s.st.GetKV("configuration"); cached != "" {
		writeJSON(w, http.StatusOK, json.RawMessage(cached))
		return
	}
	s.proxyPassthroughAndCache(w, r, "configuration")
}

// proxyPassthrough 透传回源（未做本地缓存的端点）
func (s *Server) proxyPassthrough(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	params := cloneQueryWithoutKey(r.URL.Query())
	body, code, err := s.client.GetRaw(ctx, r.URL.Path, params)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, code, body)
}

func (s *Server) proxyPassthroughAndCache(w http.ResponseWriter, r *http.Request, kvKey string) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	params := cloneQueryWithoutKey(r.URL.Query())
	body, code, err := s.client.GetRaw(ctx, r.URL.Path, params)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if code == http.StatusOK {
		s.st.SetKV(kvKey, string(body))
	}
	writeJSON(w, code, body)
}

// ================= 图片代理 =================

// handleImage 处理 /t/p/{size}{path}，代理到配置的图片模板（wsrv.nl）
func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	// r.URL.Path = /t/p/w500/xxxx.jpg
	rest := strings.TrimPrefix(r.URL.Path, "/t/p/")
	slash := strings.Index(rest, "/")
	if slash < 0 {
		http.Error(w, "invalid image path", http.StatusBadRequest)
		return
	}
	size := rest[:slash]
	imgPath := rest[slash:] // 带前导斜杠

	target := strings.ReplaceAll(s.cfg.ImageProxyTemplate, "{size}", size)
	target = strings.ReplaceAll(target, "{path}", imgPath)

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resp, err := s.imgHTTP.Do(req)
	if err != nil {
		http.Error(w, "图片代理失败: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "public, max-age=604800")
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

// ================= 辅助 =================

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func cloneQueryWithoutKey(q url.Values) url.Values {
	out := url.Values{}
	for k, vs := range q {
		if k == "api_key" {
			continue
		}
		for _, v := range vs {
			out.Add(k, v)
		}
	}
	return out
}

func writeJSON(w http.ResponseWriter, code int, data json.RawMessage) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	w.Write(data)
}

func writeJSONObj(w http.ResponseWriter, code int, obj interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(obj)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSONObj(w, code, map[string]string{"error": msg})
}

func js(m map[string]json.RawMessage, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	var s string
	json.Unmarshal(v, &s)
	return s
}

func jf(m map[string]json.RawMessage, key string) float64 {
	v, ok := m[key]
	if !ok {
		return 0
	}
	var f float64
	json.Unmarshal(v, &f)
	return f
}

func yr(date string) int {
	if len(date) >= 4 {
		if y, err := strconv.Atoi(date[:4]); err == nil {
			return y
		}
	}
	return 0
}

var _ = fmt.Sprintf
