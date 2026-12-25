package crawler

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tmdb-backup/tmdb-backup/internal/store"
	"go.uber.org/zap"
)

// exportBase TMDB 每日导出文件根地址（直连，代理通常不转发该路径）
const exportBase = "http://files.tmdb.org/p/exports"

// exportLine export 文件中每行的 JSON 结构
type exportLine struct {
	ID         int64   `json:"id"`
	Popularity float64 `json:"popularity"`
}

// exportFileName 返回指定类型、日期的导出文件名
// kind: movie / tv / person
func exportFileName(kind, date string) string {
	switch kind {
	case "movie":
		return fmt.Sprintf("movie_ids_%s.json.gz", date)
	case "tv":
		return fmt.Sprintf("tv_series_ids_%s.json.gz", date)
	case "person":
		return fmt.Sprintf("person_ids_%s.json.gz", date)
	}
	return ""
}

// latestExportDate 返回最近可用的 export 日期（从今天往前找最多 4 天）
// 优先探测远程；远程不可达时回退扫描本地缓存目录中已有的 export 文件。
func latestExportDate(kind, dir string) (string, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	for i := 0; i < 4; i++ {
		d := time.Now().UTC().AddDate(0, 0, -i).Format("01_02_2006")
		url := fmt.Sprintf("%s/%s", exportBase, exportFileName(kind, d))
		req, _ := http.NewRequest("HEAD", url, nil)
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			return d, nil
		}
	}
	// 远程不可达：扫描本地缓存目录（离线模式）
	if d := scanLocalExport(kind, dir); d != "" {
		return d, nil
	}
	return "", fmt.Errorf("%s 近 4 天无可用 export 文件（远程与本地缓存均不可用）", kind)
}

// scanLocalExport 在缓存目录中查找形如 {prefix}_MM_DD_YYYY.json.gz 的文件，返回最新日期
func scanLocalExport(kind, dir string) string {
	var prefix string
	switch kind {
	case "movie":
		prefix = "movie_ids_"
	case "tv":
		prefix = "tv_series_ids_"
	case "person":
		prefix = "person_ids_"
	default:
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var best string
	var bestT time.Time
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".json.gz") {
			continue
		}
		dateStr := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".json.gz")
		t, err := time.Parse("01_02_2006", dateStr)
		if err != nil {
			continue
		}
		if t.After(bestT) {
			bestT = t
			best = dateStr
		}
	}
	return best
}

// downloadExport 下载并缓存 export gz 文件，返回本地路径
func downloadExport(kind, date, dir string, logger *zap.SugaredLogger) (string, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	name := exportFileName(kind, date)
	local := filepath.Join(dir, name)
	if fi, err := os.Stat(local); err == nil && fi.Size() > 0 {
		logger.Infof("export 已缓存: %s", local)
		return local, nil
	}

	url := fmt.Sprintf("%s/%s", exportBase, name)
	logger.Infof("下载 export: %s", url)
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载 export 失败 HTTP %d", resp.StatusCode)
	}

	tmp := local + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	if err := os.Rename(tmp, local); err != nil {
		return "", err
	}
	return local, nil
}

// LoadExportToQueue 下载 export 并将所有 id 灌入 crawl_queue（按 popularity 过滤）
func LoadExportToQueue(kind string, minPop float64, dir string, st *store.Store, logger *zap.SugaredLogger) (int64, error) {
	date, err := latestExportDate(kind, dir)
	if err != nil {
		return 0, err
	}

	// 已导入过相同日期则跳过
	if prev, _ := st.GetExportDate(kind); prev == date {
		logger.Infof("%s export(%s) 已导入队列，跳过", kind, date)
		p, d, f, nf := st.QueueStats(kind)
		return p + d + f + nf, nil
	}

	local, err := downloadExport(kind, date, dir, logger)
	if err != nil {
		return 0, err
	}

	f, err := os.Open(local)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	defer gz.Close()

	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	batch := make([]store.QueueItem, 0, 5000)
	var total int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := st.EnqueueBatch(batch); err != nil {
			return err
		}
		batch = batch[:0]
		return nil
	}

	for sc.Scan() {
		var line exportLine
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			continue
		}
		if line.ID == 0 {
			continue
		}
		if minPop > 0 && line.Popularity < minPop {
			continue
		}
		batch = append(batch, store.QueueItem{Kind: kind, ID: line.ID, Pop: line.Popularity})
		total++
		if len(batch) >= 5000 {
			if err := flush(); err != nil {
				return total, err
			}
			logger.Infof("%s 已入队 %d ...", kind, total)
		}
	}
	if err := flush(); err != nil {
		return total, err
	}
	if err := sc.Err(); err != nil {
		return total, err
	}

	st.SetCrawlState(kind, date, total)
	logger.Infof("%s export(%s) 入队完成，共 %d 条", kind, date, total)
	return total, nil
}
