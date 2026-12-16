package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type pdfRequest struct {
	ProID int `json:"proId"`
}

// DownloadPDFs 并发下载有中选学生的项目申请书 PDF
// limit > 0 时仅下载前 limit 个（方便测试），limit <= 0 时下载全部
func (c *Crawler) DownloadPDFs(ctx context.Context, projects []Project, outDir string, workers int, limit int) (downloaded int, skipped int, failed int, err error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return 0, 0, 0, fmt.Errorf("create pdf dir: %w", err)
	}
	if workers <= 0 {
		workers = 6
	}

	// 仅对有中选学生的项目尝试下载申请书
	var targets []Project
	for _, p := range projects {
		if strings.TrimSpace(p.MatchedStudentName) == "" {
			skipped++
			continue
		}
		targets = append(targets, p)
		if limit > 0 && len(targets) >= limit {
			break
		}
	}

	jobs := make(chan Project, len(targets))
	for _, p := range targets {
		jobs <- p
	}
	close(jobs)

	var (
		okCount   atomic.Int64
		failCount atomic.Int64
		skipCount atomic.Int64
		wg        sync.WaitGroup
	)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				status, dlErr := c.downloadSinglePDF(ctx, p, outDir)
				switch status {
				case "ok":
					okCount.Add(1)
				case "skip":
					skipCount.Add(1)
				default:
					failCount.Add(1)
					if dlErr != nil {
						fmt.Printf("[PDF] failed proId=%d (%s): %v\n", p.ProID, p.ProgramCode, dlErr)
					}
				}
			}
		}()
	}

	wg.Wait()
	return int(okCount.Load()), skipped + int(skipCount.Load()), int(failCount.Load()), nil
}

func (c *Crawler) downloadSinglePDF(ctx context.Context, p Project, outDir string) (string, error) {
	bodyBytes, err := json.Marshal(pdfRequest{ProID: p.ProID})
	if err != nil {
		return "fail", err
	}

	for attempt := 1; attempt <= defaultMaxRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, publicAppPDFURL, bytes.NewReader(bodyBytes))
		if err != nil {
			return "fail", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", defaultUserAgent)
		req.Header.Set("Origin", "https://summer.ospp.ac.cn")
		req.Header.Set("Referer", "https://summer.ospp.ac.cn/2025/org/projectlist")

		resp, err := c.client.Do(req)
		if err != nil {
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				time.Sleep(time.Duration(attempt) * time.Second)
				continue
			}
			return "skip", nil
		}

		ct := strings.ToLower(resp.Header.Get("Content-Type"))
		if !strings.Contains(ct, "application/pdf") || !bytes.HasPrefix(data, []byte("%PDF")) {
			return "skip", nil
		}

		filename := fmt.Sprintf("%s_%d.pdf", p.ProgramCode, p.ProID)
		savePath := filepath.Join(outDir, filename)
		if err := os.WriteFile(savePath, data, 0o644); err != nil {
			return "fail", err
		}
		return "ok", nil
	}

	return "fail", fmt.Errorf("exceeded max retries")
}
