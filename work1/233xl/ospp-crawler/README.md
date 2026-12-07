# OSPP 2025 爬虫 (`ospp-crawler`)

爬取开源之夏 2025（<https://summer.ospp.ac.cn/2025/org/projectlist>）全部项目信息。

## 功能

- **自动翻页爬取**：调用 `POST https://summer.ospp.ac.cn/2025/api/getProList`，自动计算并抓取全部 565 个项目。
- **提取字段**：项目编号（`program_code`）、项目名称（`program_name`）、社区名称（`org_name`）、项目难度（`difficulty`）、支持语言（`support_language`）。
- **超时与重试**：配置 HTTP 请求超时及 429/5xx 指数退避重试。
- **Bonus 1（申请书 PDF）**：调用 `POST https://summer.ospp.ac.cn/2025/api/publicApplication`，并发下载中选项目的申请书 PDF 至 `pdfs/` 目录。
- **Bonus 2（并发爬取与加速比）**：通过 Goroutine + Worker Pool 并发抓取，自动对比串行与并发耗时并输出加速比。
- **Bonus 3（SQLite 存储）**：使用纯 Go SQLite 驱动 `modernc.org/sqlite` 将全部项目数据写入 `data.db`。
- **`.gitignore`**：已忽略 `data.json`、`data.db`、`pdfs/` 及编译产物。

## 运行方式

```bash
# 基础运行（串行 + 并发对比，生成 data.json 和 data.db）
go run .

# 同时下载全部中选项目的申请书 PDF
go run . -pdf

# 仅下载前 5 份 PDF 用于快速验证
go run . -pdf -pdf-limit=5
```

## 实测加速比

| 模式 | 项目数 | 耗时 | 加速比 |
| :--- | :---: | :---: | :---: |
| 串行自动翻页 (`pageSize=50`) | 565 | 42.46s | 1.00x |
| 并发爬取 (`workers=8`) | 565 | 10.89s | **3.90x** |
