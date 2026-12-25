package crawler

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/tmdb-backup/tmdb-backup/internal/store"
	"github.com/tmdb-backup/tmdb-backup/internal/tmdb"
	"go.uber.org/zap"
)

// Crawler 预爬调度器
type Crawler struct {
	st           *store.Store
	client       *tmdb.Client
	logger       *zap.SugaredLogger
	concurrency  int
	minPop       float64
	fetchPersons bool
	exportDir    string

	running int32
	// forceRefresh 为 1 时（增量更新模式）强制重抓所有季，覆盖旧数据
	forceRefresh int32
	// 进度计数（原子）
	stats struct {
		movieDone, tvDone, personDone int64
	}
}

// New 创建 Crawler
func New(st *store.Store, client *tmdb.Client, logger *zap.SugaredLogger,
	concurrency int, minPop float64, fetchPersons bool, exportDir string) *Crawler {
	return &Crawler{
		st:           st,
		client:       client,
		logger:       logger,
		concurrency:  concurrency,
		minPop:       minPop,
		fetchPersons: fetchPersons,
		exportDir:    exportDir,
	}
}

// IsRunning 是否正在爬取
func (c *Crawler) IsRunning() bool { return atomic.LoadInt32(&c.running) == 1 }

// DrainOnly 仅消费指定类型的现有队列，不加载 export（用于 person 等已从 credits 发现入队的类型）
func (c *Crawler) DrainOnly(ctx context.Context, kinds []string) error {
	if !atomic.CompareAndSwapInt32(&c.running, 0, 1) {
		c.logger.Warn("爬虫已在运行，跳过")
		return nil
	}
	defer atomic.StoreInt32(&c.running, 0)

	var wg sync.WaitGroup
	for _, kind := range kinds {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			c.logger.Infof("=== queue drain %s ===", k)
			c.drainQueue(ctx, k)
			c.logger.Infof("=== %s drain done ===", k)
		}(kind)
	}
	wg.Wait()
	return ctx.Err()
}

// Run 执行完整预爬流程（阻塞）。ctx 取消即优雅停止。
// 各类型并行抓取（共享全局令牌桶限流，总请求速率不会翻倍）。
func (c *Crawler) Run(ctx context.Context, kinds []string) error {
	if !atomic.CompareAndSwapInt32(&c.running, 0, 1) {
		c.logger.Warn("爬虫已在运行")
		return nil
	}
	defer atomic.StoreInt32(&c.running, 0)

	// 先串行把各类型 export 灌入队列（写库操作，避免并发写冲突）
	for _, kind := range kinds {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.logger.Infof("=== 加载 %s export 到队列 ===", kind)
		if _, err := LoadExportToQueue(kind, c.minPop, c.exportDir, c.st, c.logger); err != nil {
			c.logger.Errorf("%s export 加载失败: %v", kind, err)
		}
	}

	// 各类型并行消费队列
	var wg sync.WaitGroup
	for _, kind := range kinds {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			c.logger.Infof("=== 开始抓取 %s ===", k)
			c.drainQueue(ctx, k)
			c.logger.Infof("=== %s 抓取结束 ===", k)
		}(kind)
	}
	wg.Wait()
	return ctx.Err()
}

// RunChanges 增量更新：拉取各类型近期变更 ID，重置为待抓取并重新抓取。
// startDate/endDate 格式 YYYY-MM-DD，留空默认 TMDB 最近 24 小时。
func (c *Crawler) RunChanges(ctx context.Context, kinds []string, startDate, endDate string) error {
	if !atomic.CompareAndSwapInt32(&c.running, 0, 1) {
		c.logger.Warn("爬虫已在运行，跳过本次增量更新")
		return nil
	}
	defer atomic.StoreInt32(&c.running, 0)

	// 增量更新：changes 命中的剧集需强制重抓所有季（正在连载的季会新增集）
	atomic.StoreInt32(&c.forceRefresh, 1)
	defer atomic.StoreInt32(&c.forceRefresh, 0)

	for _, kind := range kinds {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.logger.Infof("=== 拉取 %s 变更列表 ===", kind)
		ids, err := c.client.Changes(ctx, kind, startDate, endDate)
		if err != nil {
			c.logger.Errorf("%s changes 拉取失败: %v", kind, err)
			continue
		}
		n, err := c.st.RequeueChanged(kind, ids)
		if err != nil {
			c.logger.Errorf("%s 变更入队失败: %v", kind, err)
			continue
		}
		c.logger.Infof("%s 变更 %d 条已入队，开始重新抓取", kind, n)
	}

	var wg sync.WaitGroup
	for _, kind := range kinds {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			c.drainQueue(ctx, k)
			c.logger.Infof("=== %s 增量更新结束 ===", k)
		}(kind)
	}
	wg.Wait()
	return ctx.Err()
}

// drainQueue 并发消费某类型队列直至清空或 ctx 取消
func (c *Crawler) drainQueue(ctx context.Context, kind string) {
	jobs := make(chan store.QueueItem, c.concurrency*2)
	var wg sync.WaitGroup

	for i := 0; i < c.concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				c.process(ctx, it)
			}
		}()
	}

	for {
		if ctx.Err() != nil {
			break
		}
		items, err := c.st.NextPending(kind, c.concurrency*4)
		if err != nil {
			c.logger.Errorf("读取队列失败: %v", err)
			break
		}
		if len(items) == 0 {
			break // 队列已空
		}
		for _, it := range items {
			select {
			case <-ctx.Done():
				close(jobs)
				wg.Wait()
				return
			case jobs <- it:
			}
		}
	}
	close(jobs)
	wg.Wait()
}

// process 抓取并存储单个条目
func (c *Crawler) process(ctx context.Context, it store.QueueItem) {
	var data []byte
	var code int
	var err error

	switch it.Kind {
	case "movie":
		data, code, err = c.client.MovieDetail(ctx, it.ID)
	case "tv":
		data, code, err = c.client.TVDetail(ctx, it.ID)
	case "person":
		data, code, err = c.client.PersonDetail(ctx, it.ID)
	}

	if err != nil {
		c.st.MarkQueue(it.Kind, it.ID, store.QueueFailed)
		c.logger.Debugf("%s/%d 抓取失败: %v", it.Kind, it.ID, err)
		return
	}
	if code == 404 {
		c.st.MarkQueue(it.Kind, it.ID, store.QueueNotFound)
		return
	}

	if err := c.save(it.Kind, it.ID, it.Pop, data); err != nil {
		c.st.MarkQueue(it.Kind, it.ID, store.QueueFailed)
		c.logger.Debugf("%s/%d 存储失败: %v", it.Kind, it.ID, err)
		return
	}
	c.st.MarkQueue(it.Kind, it.ID, store.QueueDone)

	// 关联 person 发现：从 credits 中提取 cast/crew id 入队
	if c.fetchPersons && (it.Kind == "movie" || it.Kind == "tv") {
		c.discoverPersons(data)
	}

	// TV：逐季抓取每集详情
	if it.Kind == "tv" {
		c.fetchSeasons(ctx, it.ID, data)
	}

	switch it.Kind {
	case "movie":
		n := atomic.AddInt64(&c.stats.movieDone, 1)
		if n%500 == 0 {
			c.logger.Infof("movie 已完成 %d", n)
		}
	case "tv":
		n := atomic.AddInt64(&c.stats.tvDone, 1)
		if n%200 == 0 {
			c.logger.Infof("tv 已完成 %d", n)
		}
	case "person":
		n := atomic.AddInt64(&c.stats.personDone, 1)
		if n%500 == 0 {
			c.logger.Infof("person 已完成 %d", n)
		}
	}
}

// save 解析索引字段并写库
func (c *Crawler) save(kind string, id int64, pop float64, data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	switch kind {
	case "movie":
		return c.st.UpsertMovie(store.MovieIndex{
			ID:            id,
			Title:         jsonStr(m, "title"),
			OriginalTitle: jsonStr(m, "original_title"),
			ReleaseDate:   jsonStr(m, "release_date"),
			Year:          yearOf(jsonStr(m, "release_date")),
			Popularity:    pop,
			VoteAverage:   jsonFloat(m, "vote_average"),
			IMDbID:        jsonStr(m, "imdb_id"),
			PosterPath:    jsonStr(m, "poster_path"),
		}, data)
	case "tv":
		return c.st.UpsertTV(store.TVIndex{
			ID:           id,
			Name:         jsonStr(m, "name"),
			OriginalName: jsonStr(m, "original_name"),
			FirstAirDate: jsonStr(m, "first_air_date"),
			Year:         yearOf(jsonStr(m, "first_air_date")),
			Popularity:   pop,
			VoteAverage:  jsonFloat(m, "vote_average"),
			PosterPath:   jsonStr(m, "poster_path"),
		}, data)
	case "person":
		return c.st.UpsertPerson(store.PersonIndex{
			ID:          id,
			Name:        jsonStr(m, "name"),
			Popularity:  pop,
			ProfilePath: jsonStr(m, "profile_path"),
		}, data)
	}
	return nil
}

// fetchSeasons 解析 tv 顶层的 seasons 列表，逐季抓取每集详情并入库
func (c *Crawler) fetchSeasons(ctx context.Context, tvID int64, data []byte) {
	var doc struct {
		Seasons []struct {
			SeasonNumber int `json:"season_number"`
		} `json:"seasons"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return
	}
	for _, s := range doc.Seasons {
		if ctx.Err() != nil {
			return
		}
		// 全量模式：已抓过的季跳过（断点续爬）
		// 增量模式(forceRefresh=1)：强制重抓，覆盖旧数据（正在连载季会新增集）
		if atomic.LoadInt32(&c.forceRefresh) == 0 {
			if existing, _ := c.st.GetTVSeason(tvID, s.SeasonNumber); existing != nil {
				continue
			}
		}
		body, code, err := c.client.TVSeasonDetail(ctx, tvID, s.SeasonNumber)
		if err != nil || code != 200 {
			c.logger.Debugf("tv/%d season/%d 抓取失败: code=%d err=%v", tvID, s.SeasonNumber, code, err)
			continue
		}
		if err := c.st.UpsertTVSeason(tvID, s.SeasonNumber, body); err != nil {
			c.logger.Debugf("tv/%d season/%d 存储失败: %v", tvID, s.SeasonNumber, err)
		}
	}
}

// discoverPersons 从详情 JSON 的 credits 提取 person id 入队
func (c *Crawler) discoverPersons(data []byte) {
	var doc struct {
		Credits struct {
			Cast []struct {
				ID         int64   `json:"id"`
				Popularity float64 `json:"popularity"`
			} `json:"cast"`
			Crew []struct {
				ID         int64   `json:"id"`
				Popularity float64 `json:"popularity"`
			} `json:"crew"`
		} `json:"credits"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return
	}
	for _, p := range doc.Credits.Cast {
		if p.ID > 0 {
			c.st.EnqueueOne("person", p.ID, p.Popularity)
		}
	}
	for _, p := range doc.Credits.Crew {
		if p.ID > 0 {
			c.st.EnqueueOne("person", p.ID, p.Popularity)
		}
	}
}

// Progress 返回各类型进度快照
func (c *Crawler) Progress() map[string]map[string]int64 {
	out := make(map[string]map[string]int64)
	for _, k := range []string{"movie", "tv", "person"} {
		p, d, f, nf := c.st.QueueStats(k)
		out[k] = map[string]int64{"pending": p, "done": d, "failed": f, "notfound": nf}
	}
	return out
}

// ---------- JSON 辅助 ----------

func jsonStr(m map[string]json.RawMessage, key string) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(v, &s); err != nil {
		return ""
	}
	return s
}

func jsonFloat(m map[string]json.RawMessage, key string) float64 {
	v, ok := m[key]
	if !ok {
		return 0
	}
	var f float64
	json.Unmarshal(v, &f)
	return f
}

func yearOf(date string) int {
	if len(date) >= 4 {
		if y, err := strconv.Atoi(date[:4]); err == nil {
			return y
		}
	}
	return 0
}

