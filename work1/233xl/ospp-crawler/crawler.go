package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sync"
	"time"
)

const (
	proListURL        = "https://summer.ospp.ac.cn/2025/api/getProList"
	publicAppPDFURL   = "https://summer.ospp.ac.cn/2025/api/publicApplication"
	defaultUserAgent  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	defaultPageSize   = 50
	defaultMaxRetries = 3
)

// ProListRequest 请求项目列表的 JSON 结构
type ProListRequest struct {
	PageNum         int      `json:"pageNum"`
	PageSize        int      `json:"pageSize"`
	ProgramName     string   `json:"programName"`
	Difficulty      []string `json:"difficulty"`
	Lang            string   `json:"lang"`
	OrgName         []string `json:"orgName"`
	TechTag         []string `json:"techTag"`
	SupportLanguage []int    `json:"supportLanguage"`
}

// RawProject 接口返回的原始项目结构
type RawProject struct {
	ProID              int     `json:"proId"`
	ProgramCode        string  `json:"programCode"`
	ProgramName        string  `json:"programName"`
	ProgramNameEN      *string `json:"programNameEN"`
	OrgName            string  `json:"orgName"`
	Difficulty         string  `json:"difficulty"`
	SupportLanguage    int     `json:"supportLanguage"`
	MatchedStudentName *string `json:"matchedStudentName"`
}

// ProListResponse 接口返回的分页响应
type ProListResponse struct {
	Total int          `json:"total"`
	Rows  []RawProject `json:"rows"`
	Code  int          `json:"code"`
	Msg   *string      `json:"msg"`
}

// Project 清洗后需要保存的项目信息
type Project struct {
	ProID              int    `json:"pro_id"`
	ProgramCode        string `json:"program_code"`
	ProgramName        string `json:"program_name"`
	OrgName            string `json:"org_name"`
	Difficulty         string `json:"difficulty"`
	SupportLanguage    string `json:"support_language"`
	MatchedStudentName string `json:"matched_student_name,omitempty"`
}

// Crawler OSPP 爬虫客户端
type Crawler struct {
	client   *http.Client
	pageSize int
}

func NewCrawler(pageSize int) *Crawler {
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	return &Crawler{
		client: &http.Client{
			Timeout: 20 * time.Second,
		},
		pageSize: pageSize,
	}
}

func formatSupportLanguage(code int) string {
	switch code {
	case 0:
		return "中文/英文"
	case 1:
		return "中文"
	case 2:
		return "英文"
	default:
		return fmt.Sprintf("未知(%d)", code)
	}
}

func toProject(raw RawProject) Project {
	student := ""
	if raw.MatchedStudentName != nil {
		student = *raw.MatchedStudentName
	}
	return Project{
		ProID:              raw.ProID,
		ProgramCode:        raw.ProgramCode,
		ProgramName:        raw.ProgramName,
		OrgName:            raw.OrgName,
		Difficulty:         raw.Difficulty,
		SupportLanguage:    formatSupportLanguage(raw.SupportLanguage),
		MatchedStudentName: student,
	}
}

// FetchPage 抓取单页项目列表（带超时与指数退避重试）
func (c *Crawler) FetchPage(ctx context.Context, pageNum int) (*ProListResponse, error) {
	reqPayload := ProListRequest{
		PageNum:         pageNum,
		PageSize:        c.pageSize,
		ProgramName:     "",
		Difficulty:      []string{},
		Lang:            "zh",
		OrgName:         []string{},
		TechTag:         []string{},
		SupportLanguage: []int{},
	}

	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	var lastErr error
	for attempt := 1; attempt <= defaultMaxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, proListURL, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("User-Agent", defaultUserAgent)
		req.Header.Set("Origin", "https://summer.ospp.ac.cn")
		req.Header.Set("Referer", "https://summer.ospp.ac.cn/2025/org/projectlist")

		resp, err := c.client.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("unexpected status code %d on page %d", resp.StatusCode, pageNum)
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				time.Sleep(time.Duration(attempt) * time.Second)
				continue
			}
			return nil, lastErr
		}

		var result ProListResponse
		if err := json.Unmarshal(respBody, &result); err != nil {
			return nil, fmt.Errorf("unmarshal response page %d: %w", pageNum, err)
		}
		return &result, nil
	}

	return nil, fmt.Errorf("fetch page %d failed after %d attempts: %w", pageNum, defaultMaxRetries, lastErr)
}

// CrawlSequential 串行自动翻页爬取全部项目
func (c *Crawler) CrawlSequential(ctx context.Context) ([]Project, error) {
	var projects []Project
	pageNum := 1

	for {
		resp, err := c.FetchPage(ctx, pageNum)
		if err != nil {
			return nil, err
		}
		if len(resp.Rows) == 0 {
			break
		}
		for _, row := range resp.Rows {
			projects = append(projects, toProject(row))
		}
		if len(projects) >= resp.Total {
			break
		}
		pageNum++
	}

	return projects, nil
}

// CrawlConcurrent 并发爬取全部项目（先请求第 1 页获取总数，再用 worker pool 并发抓取剩余页）
func (c *Crawler) CrawlConcurrent(ctx context.Context, workers int) ([]Project, error) {
	if workers <= 0 {
		workers = 8
	}

	firstResp, err := c.FetchPage(ctx, 1)
	if err != nil {
		return nil, err
	}

	totalPages := int(math.Ceil(float64(firstResp.Total) / float64(c.pageSize)))
	if totalPages <= 1 {
		projects := make([]Project, 0, len(firstResp.Rows))
		for _, row := range firstResp.Rows {
			projects = append(projects, toProject(row))
		}
		return projects, nil
	}

	// 按页号存放结果，保证最终顺序与串行一致
	pageResults := make([][]Project, totalPages)
	pageResults[0] = make([]Project, 0, len(firstResp.Rows))
	for _, row := range firstResp.Rows {
		pageResults[0] = append(pageResults[0], toProject(row))
	}

	jobs := make(chan int, totalPages-1)
	for p := 2; p <= totalPages; p++ {
		jobs <- p
	}
	close(jobs)

	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
	)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for pageNum := range jobs {
				resp, err := c.FetchPage(ctx, pageNum)
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}
				pageProjects := make([]Project, 0, len(resp.Rows))
				for _, row := range resp.Rows {
					pageProjects = append(pageProjects, toProject(row))
				}
				pageResults[pageNum-1] = pageProjects
			}
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	projects := make([]Project, 0, firstResp.Total)
	for _, list := range pageResults {
		projects = append(projects, list...)
	}
	return projects, nil
}
