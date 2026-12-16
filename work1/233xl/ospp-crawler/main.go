package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"
)

func main() {
	pageSize := flag.Int("page-size", 50, "每页抓取的项目数量")
	workers := flag.Int("workers", 8, "并发爬取的协程数")
	jsonOut := flag.String("json", "data.json", "JSON 输出路径")
	dbOut := flag.String("db", "data.db", "SQLite 数据库输出路径")
	downloadPDF := flag.Bool("pdf", false, "是否下载中选项目的申请书 PDF")
	pdfDir := flag.String("pdf-dir", "pdfs", "PDF 保存目录")
	pdfLimit := flag.Int("pdf-limit", 0, "限制下载的 PDF 数量（0 表示下载全部）")
	flag.Parse()

	ctx := context.Background()
	crawler := NewCrawler(*pageSize)

	fmt.Println("=== 1. 串行自动翻页爬取 OSPP 2025 项目列表 ===")
	seqStart := time.Now()
	seqProjects, err := crawler.CrawlSequential(ctx)
	if err != nil {
		log.Fatalf("串行爬取失败: %v", err)
	}
	seqDuration := time.Since(seqStart)
	fmt.Printf("串行爬取完成：共 %d 个项目，耗时 %v\n\n", len(seqProjects), seqDuration)

	fmt.Printf("=== 2. 并发爬取 OSPP 2025 项目列表 (workers=%d) ===\n", *workers)
	concStart := time.Now()
	concProjects, err := crawler.CrawlConcurrent(ctx, *workers)
	if err != nil {
		log.Fatalf("并发爬取失败: %v", err)
	}
	concDuration := time.Since(concStart)
	speedup := float64(seqDuration) / float64(concDuration)
	fmt.Printf("并发爬取完成：共 %d 个项目，耗时 %v\n", len(concProjects), concDuration)
	fmt.Printf("加速比 (串行耗时 / 并发耗时)：%.2fx\n\n", speedup)

	fmt.Printf("=== 3. 保存数据到 %s 与 %s ===\n", *jsonOut, *dbOut)
	if err := SaveJSON(*jsonOut, concProjects); err != nil {
		log.Fatalf("保存 JSON 失败: %v", err)
	}
	fmt.Printf("已写入 %s\n", *jsonOut)

	if err := SaveSQLite(*dbOut, concProjects); err != nil {
		log.Fatalf("保存 SQLite 失败: %v", err)
	}
	fmt.Printf("已写入 %s\n", *dbOut)

	if *downloadPDF {
		fmt.Printf("\n=== 4. 并发下载申请书 PDF 到 %s ===\n", *pdfDir)
		pdfStart := time.Now()
		ok, skipped, failed, err := crawler.DownloadPDFs(ctx, concProjects, *pdfDir, *workers, *pdfLimit)
		if err != nil {
			log.Fatalf("下载 PDF 失败: %v", err)
		}
		fmt.Printf("PDF 下载完成：成功 %d，跳过 %d，失败 %d，耗时 %v\n", ok, skipped, failed, time.Since(pdfStart))
	}
}
