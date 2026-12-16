package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	_ "modernc.org/sqlite"
)

// SaveJSON 将项目列表格式化保存到 JSON 文件
func SaveJSON(path string, projects []Project) error {
	data, err := json.MarshalIndent(projects, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write json file: %w", err)
	}
	return nil
}

// SaveSQLite 将项目列表存入 SQLite 数据库
func SaveSQLite(dbPath string, projects []Project) error {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	createTableSQL := `
	CREATE TABLE IF NOT EXISTS projects (
		pro_id INTEGER PRIMARY KEY,
		program_code TEXT NOT NULL,
		program_name TEXT NOT NULL,
		org_name TEXT NOT NULL,
		difficulty TEXT NOT NULL,
		support_language TEXT NOT NULL,
		matched_student_name TEXT
	);`
	if _, err := db.Exec(createTableSQL); err != nil {
		return fmt.Errorf("create table: %w", err)
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
	INSERT OR REPLACE INTO projects (
		pro_id, program_code, program_name, org_name, difficulty, support_language, matched_student_name
	) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare insert: %w", err)
	}
	defer stmt.Close()

	for _, p := range projects {
		if _, err := stmt.Exec(
			p.ProID,
			p.ProgramCode,
			p.ProgramName,
			p.OrgName,
			p.Difficulty,
			p.SupportLanguage,
			p.MatchedStudentName,
		); err != nil {
			return fmt.Errorf("insert project %s: %w", p.ProgramCode, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
