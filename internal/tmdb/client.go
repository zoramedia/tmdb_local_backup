package tmdb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
)

// Client TMDB API 客户端（带限流、429/5xx 退避重试、语言回退）
type Client struct {
	base       string
	key        string
	lang       string
	fallback   string
	http       *http.Client
	logger     *zap.SugaredLogger
	minRetries int
	backoffMS  int
	// 令牌桶节流：每次请求前从 ticker 取令牌
	throttle <-chan time.Time
}

// Options 客户端参数
type Options struct {
	Base          string
	Key           string
	Language      string
	Fallback      string
	MaxRetries    int
	BackoffBaseMS int
	MinIntervalMS int
}

// New 创建客户端
func New(opt Options, logger *zap.SugaredLogger) *Client {
	interval := time.Duration(opt.MinIntervalMS) * time.Millisecond
	if interval <= 0 {
		interval = time.Millisecond
	}
	return &Client{
		base:       strings.TrimRight(opt.Base, "/"),
		key:        opt.Key,
		lang:       opt.Language,
		fallback:   opt.Fallback,
		logger:     logger,
		minRetries: opt.MaxRetries,
		backoffMS:  opt.BackoffBaseMS,
		throttle:   time.Tick(interval),
		http: &http.Client{
			Timeout: 25 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 50,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

// get 执行带重试的 GET，返回原始 body
func (c *Client) get(ctx context.Context, path string, params url.Values) ([]byte, int, error) {
	if params == nil {
		params = url.Values{}
	}
	params.Set("api_key", c.key)
	fullURL := fmt.Sprintf("%s%s?%s", c.base, path, params.Encode())

	var lastErr error
	for attempt := 0; attempt <= c.minRetries; attempt++ {
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-c.throttle:
		}

		if attempt > 0 {
			// 指数退避 + 抖动
			backoff := time.Duration(c.backoffMS*(1<<uint(attempt-1))) * time.Millisecond
			backoff += time.Duration(rand.Intn(500)) * time.Millisecond
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
			c.logger.Debugf("重试 %d/%d (%s) 退避 %v", attempt, c.minRetries, path, backoff)
			select {
			case <-ctx.Done():
				return nil, 0, ctx.Err()
			case <-time.After(backoff):
			}
		}

		req, err := http.NewRequestWithContext(ctx, "GET", fullURL, nil)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; tmdb-backup/1.0)")

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusOK:
			return body, resp.StatusCode, nil
		case resp.StatusCode == http.StatusNotFound:
			return body, resp.StatusCode, nil // 明确不存在，不重试
		case resp.StatusCode == http.StatusUnauthorized:
			return body, resp.StatusCode, fmt.Errorf("401 未授权（API Key 无效）")
		case resp.StatusCode == http.StatusTooManyRequests:
			// 遵循 Retry-After
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, e := time.ParseDuration(ra + "s"); e == nil {
					c.logger.Warnf("429 限流，Retry-After=%s", ra)
					select {
					case <-ctx.Done():
						return nil, resp.StatusCode, ctx.Err()
					case <-time.After(secs):
					}
				}
			}
			lastErr = fmt.Errorf("429 限流")
			continue
		case resp.StatusCode >= 500:
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		default:
			return body, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
	}
	return nil, 0, fmt.Errorf("请求失败（已重试 %d 次）: %w", c.minRetries, lastErr)
}

// GetRaw 通用原始请求（供 API 回源透传）
func (c *Client) GetRaw(ctx context.Context, path string, params url.Values) ([]byte, int, error) {
	return c.get(ctx, path, params)
}

// Changes 拉取指定类型近期变更的 ID 列表（TMDB /3/{kind}/changes，分页拉全）。
// startDate/endDate 格式 YYYY-MM-DD，留空则默认最近 24 小时。
// kind: movie / tv / person
func (c *Client) Changes(ctx context.Context, kind, startDate, endDate string) ([]int64, error) {
	var ids []int64
	page := 1
	for {
		p := url.Values{}
		p.Set("page", strconv.Itoa(page))
		if startDate != "" {
			p.Set("start_date", startDate)
		}
		if endDate != "" {
			p.Set("end_date", endDate)
		}
		body, code, err := c.get(ctx, fmt.Sprintf("/3/%s/changes", kind), p)
		if err != nil {
			return ids, err
		}
		if code != http.StatusOK {
			return ids, fmt.Errorf("changes HTTP %d", code)
		}
		var resp struct {
			Results []struct {
				ID int64 `json:"id"`
			} `json:"results"`
			Page       int `json:"page"`
			TotalPages int `json:"total_pages"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return ids, err
		}
		for _, r := range resp.Results {
			ids = append(ids, r.ID)
		}
		if resp.Page >= resp.TotalPages || resp.TotalPages == 0 {
			break
		}
		page++
	}
	return ids, nil
}

// mergeFallback 若主语言文档某字段为空，用回退语言文档补齐
func mergeFallback(primary, fallback map[string]json.RawMessage, fields ...string) {
	for _, f := range fields {
		pv, ok := primary[f]
		if !ok || isEmptyJSON(pv) {
			if fv, ok2 := fallback[f]; ok2 && !isEmptyJSON(fv) {
				primary[f] = fv
			}
		}
	}
}

func isEmptyJSON(v json.RawMessage) bool {
	s := strings.TrimSpace(string(v))
	return s == "" || s == `""` || s == "null" || s == "[]" || s == "{}"
}

// MovieDetail 拉取电影详情（zh-CN 主 + en-US 回退合并），带 append_to_response
func (c *Client) MovieDetail(ctx context.Context, id int64) ([]byte, int, error) {
	return c.detailWithFallback(ctx, fmt.Sprintf("/3/movie/%d", id),
		"credits,images,videos,external_ids,keywords,release_dates",
		[]string{"overview", "title", "tagline"})
}

// TVDetail 拉取剧集详情
func (c *Client) TVDetail(ctx context.Context, id int64) ([]byte, int, error) {
	return c.detailWithFallback(ctx, fmt.Sprintf("/3/tv/%d", id),
		"credits,aggregate_credits,images,videos,external_ids,keywords,content_ratings",
		[]string{"overview", "name", "tagline"})
}

// TVSeasonDetail 拉取某季逐集详情（/tv/{id}/season/{n}），中英回退 overview
func (c *Client) TVSeasonDetail(ctx context.Context, tvID int64, seasonNum int) ([]byte, int, error) {
	path := fmt.Sprintf("/3/tv/%d/season/%d", tvID, seasonNum)
	p := url.Values{}
	p.Set("language", c.lang)
	primary, code, err := c.get(ctx, path, p)
	if err != nil || code != http.StatusOK {
		return primary, code, err
	}
	if c.fallback == "" || c.fallback == c.lang {
		return primary, code, nil
	}
	// 逐集 overview 常缺中文，用英文补齐每一集
	var pdoc struct {
		Overview string `json:"overview"`
		Episodes []struct {
			Overview string `json:"overview"`
		} `json:"episodes"`
	}
	if json.Unmarshal(primary, &pdoc) != nil {
		return primary, code, nil
	}
	needFallback := isEmptyJSON(json.RawMessage(`"` + pdoc.Overview + `"`))
	for _, e := range pdoc.Episodes {
		if e.Overview == "" {
			needFallback = true
			break
		}
	}
	if !needFallback {
		return primary, code, nil
	}
	fp := url.Values{}
	fp.Set("language", c.fallback)
	fb, fcode, ferr := c.get(ctx, path, fp)
	if ferr != nil || fcode != http.StatusOK {
		return primary, code, nil
	}
	merged := mergeSeasonOverview(primary, fb)
	return merged, code, nil
}

// mergeSeasonOverview 用英文季文档补齐主文档中空的季/集 overview
func mergeSeasonOverview(primary, fallback []byte) []byte {
	var pm map[string]json.RawMessage
	var fm map[string]json.RawMessage
	if json.Unmarshal(primary, &pm) != nil || json.Unmarshal(fallback, &fm) != nil {
		return primary
	}
	// 季级 overview
	if v, ok := pm["overview"]; !ok || isEmptyJSON(v) {
		if fv, ok := fm["overview"]; ok {
			pm["overview"] = fv
		}
	}
	// 集级 overview：按 episode_number 对齐
	var pEps []map[string]json.RawMessage
	var fEps []map[string]json.RawMessage
	if pm["episodes"] != nil {
		json.Unmarshal(pm["episodes"], &pEps)
	}
	if fm["episodes"] != nil {
		json.Unmarshal(fm["episodes"], &fEps)
	}
	fByNum := make(map[string]json.RawMessage)
	for _, e := range fEps {
		if n, ok := e["episode_number"]; ok {
			if ov, ok := e["overview"]; ok {
				fByNum[string(n)] = ov
			}
		}
	}
	for i := range pEps {
		ov, hasOv := pEps[i]["overview"]
		if !hasOv || isEmptyJSON(ov) {
			if n, ok := pEps[i]["episode_number"]; ok {
				if fov, ok := fByNum[string(n)]; ok {
					pEps[i]["overview"] = fov
				}
			}
		}
	}
	if newEps, err := json.Marshal(pEps); err == nil {
		pm["episodes"] = newEps
	}
	if merged, err := json.Marshal(pm); err == nil {
		return merged
	}
	return primary
}

// PersonDetail 拉取人物详情
func (c *Client) PersonDetail(ctx context.Context, id int64) ([]byte, int, error) {
	return c.detailWithFallback(ctx, fmt.Sprintf("/3/person/%d", id),
		"images,external_ids,combined_credits",
		[]string{"biography"})
}

// detailWithFallback 主语言拉取，空字段用回退语言补齐
func (c *Client) detailWithFallback(ctx context.Context, path, append string, fallbackFields []string) ([]byte, int, error) {
	p := url.Values{}
	p.Set("language", c.lang)
	p.Set("append_to_response", append)
	p.Set("include_image_language", "zh,en,null")
	primary, code, err := c.get(ctx, path, p)
	if err != nil || code != http.StatusOK {
		return primary, code, err
	}

	if c.fallback == "" || c.fallback == c.lang {
		return primary, code, nil
	}

	var pm map[string]json.RawMessage
	if err := json.Unmarshal(primary, &pm); err != nil {
		return primary, code, nil // 解析失败直接返回原文
	}

	// 判断是否需要回退：任一目标字段为空才发起第二次请求
	needFallback := false
	for _, f := range fallbackFields {
		if v, ok := pm[f]; !ok || isEmptyJSON(v) {
			needFallback = true
			break
		}
	}
	if !needFallback {
		return primary, code, nil
	}

	fp := url.Values{}
	fp.Set("language", c.fallback)
	fb, fcode, ferr := c.get(ctx, path, fp)
	if ferr != nil || fcode != http.StatusOK {
		return primary, code, nil
	}
	var fm map[string]json.RawMessage
	if err := json.Unmarshal(fb, &fm); err != nil {
		return primary, code, nil
	}
	mergeFallback(pm, fm, fallbackFields...)

	merged, err := json.Marshal(pm)
	if err != nil {
		return primary, code, nil
	}
	return merged, code, nil
}
