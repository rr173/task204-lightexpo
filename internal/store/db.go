// Package store 提供基于 SQLite 的持久化层。
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store 持有数据库句柄，是所有存储实现的入口。
type Store struct {
	db *sql.DB
}

// Open 打开（必要时创建）SQLite 数据库并执行建表迁移。
// 目录不存在时会自动创建。
func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create db dir: %w", err)
			}
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// 单连接串行化所有写事务，避免并发写引发 "database is locked"。
	// 试验状态转换等原子操作依赖写事务排队，而非并发写失败。
	db.SetMaxOpenConns(1)
	// 单写者、强一致性；WAL 便于崩溃后重启恢复。
	if _, err := db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		db.Close()
		return nil, fmt.Errorf("set wal: %w", err)
	}
	// 并发写排队等待的时长：状态转换等短事务在锁竞争时重试而非立即失败。
	if _, err := db.Exec(`PRAGMA busy_timeout=5000`); err != nil {
		db.Close()
		return nil, fmt.Errorf("set busy_timeout: %w", err)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable fk: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close 关闭数据库连接。
func (s *Store) Close() error { return s.db.Close() }

// DB 暴露底层句柄，供事务编排使用。
func (s *Store) DB() *sql.DB { return s.db }

// migrate 建立全部业务表。
func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS artworks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			accession_no TEXT NOT NULL UNIQUE,
			category TEXT NOT NULL DEFAULT '',
			material TEXT NOT NULL DEFAULT '',
			annual_dose_limit REAL NOT NULL,
			status TEXT NOT NULL DEFAULT 'active',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS coupons (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artwork_id INTEGER NOT NULL REFERENCES artworks(id),
			name TEXT NOT NULL,
			location TEXT NOT NULL DEFAULT '',
			exposure_limit REAL NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS light_sources (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			source_type TEXT NOT NULL DEFAULT '',
			color_temp_k INTEGER NOT NULL DEFAULT 4000,
			default_weight REAL NOT NULL DEFAULT 1.0,
			status TEXT NOT NULL DEFAULT 'draft',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS trials (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			artwork_id INTEGER NOT NULL REFERENCES artworks(id),
			name TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'planning',
			current_phase INTEGER NOT NULL DEFAULT 1,
			started_at TEXT,
			completed_at TEXT,
			sealed_at TEXT,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS trial_phases (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			trial_id INTEGER NOT NULL REFERENCES trials(id),
			seq INTEGER NOT NULL,
			name TEXT NOT NULL,
			target_dose REAL NOT NULL,
			created_at TEXT NOT NULL,
			UNIQUE(trial_id, seq)
		)`,
		`CREATE TABLE IF NOT EXISTS sample_batches (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			trial_id INTEGER NOT NULL REFERENCES trials(id),
			batch_no TEXT NOT NULL,
			light_source INTEGER NOT NULL,
			received_at TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			sample_count INTEGER NOT NULL DEFAULT 0,
			reject_reason TEXT,
			UNIQUE(trial_id, batch_no)
		)`,
		`CREATE TABLE IF NOT EXISTS sample_points (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			batch_id INTEGER NOT NULL REFERENCES sample_batches(id),
			coupon_id INTEGER NOT NULL,
			lux REAL NOT NULL,
			duration_hours REAL NOT NULL,
			spectral_weight REAL NOT NULL DEFAULT 1.0,
			measured_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS dose_cursors (
			trial_id INTEGER PRIMARY KEY,
			last_batch_id INTEGER NOT NULL DEFAULT 0,
			last_sample_id INTEGER NOT NULL DEFAULT 0,
			accumulated_dose REAL NOT NULL DEFAULT 0,
			last_integrated_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS dose_ledger (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			trial_id INTEGER NOT NULL,
			batch_id INTEGER NOT NULL,
			coupon_id INTEGER NOT NULL,
			delta_dose REAL NOT NULL,
			phase_seq INTEGER NOT NULL DEFAULT 1,
			recorded_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS pause_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			trial_id INTEGER NOT NULL REFERENCES trials(id),
			reason TEXT NOT NULL,
			paused_at TEXT NOT NULL,
			resumed_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS overlimit_reviews (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			trial_id INTEGER NOT NULL REFERENCES trials(id),
			reviewer TEXT NOT NULL,
			note TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL DEFAULT 'hold',
			reviewed_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS reports (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			trial_id INTEGER NOT NULL REFERENCES trials(id),
			version INTEGER NOT NULL,
			status TEXT NOT NULL DEFAULT 'draft',
			summary TEXT NOT NULL DEFAULT '',
			content_json TEXT NOT NULL DEFAULT '{}',
			created_at TEXT NOT NULL,
			published_at TEXT
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec schema: %w", err)
		}
	}
	return nil
}

// nowUTC 返回统一的 UTC 时间戳字符串，避免各层格式不一致。
func nowUTC() string { return time.Now().UTC().Format(time.RFC3339Nano) }
