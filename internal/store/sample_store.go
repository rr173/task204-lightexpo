package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"task204-lightexpo/internal/model"
)

// SampleStore 管理采样批与采样点的持久化。
type SampleStore struct{ db *sql.DB }

// NewSampleStore 构造采样存储。
func NewSampleStore(db *sql.DB) *SampleStore { return &SampleStore{db: db} }

// InsertBatch 插入采样批。同 trial 下 batch_no 唯一，冲突返回 ErrDuplicate。
func (s *SampleStore) InsertBatch(b *model.SampleBatch) (int64, error) {
	res, err := s.db.Exec(
		`INSERT INTO sample_batches(trial_id, batch_no, light_source, received_at, status, sample_count, reject_reason)
		 VALUES(?,?,?,?,?,?,?)`,
		b.TrialID, b.BatchNo, b.LightSource, b.ReceivedAt.Format(time.RFC3339Nano),
		b.Status, b.SampleCount, b.RejectReason)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, model.ErrDuplicate
		}
		return 0, fmt.Errorf("insert sample batch: %w", err)
	}
	return res.LastInsertId()
}

// BatchExists 判断同 trial 下批次号是否已存在。
func (s *SampleStore) BatchExists(trialID int64, batchNo string) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(1) FROM sample_batches WHERE trial_id=? AND batch_no=?`,
		trialID, batchNo).Scan(&n)
	return n > 0, err
}

// GetBatch 读取采样批。
func (s *SampleStore) GetBatch(id int64) (*model.SampleBatch, error) {
	row := s.db.QueryRow(`SELECT id,trial_id,batch_no,light_source,received_at,status,sample_count,reject_reason
		FROM sample_batches WHERE id=?`, id)
	var b model.SampleBatch
	var received sql.NullString
	var reason sql.NullString
	if err := row.Scan(&b.ID, &b.TrialID, &b.BatchNo, &b.LightSource, &received,
		&b.Status, &b.SampleCount, &reason); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	if received.Valid {
		b.ReceivedAt, _ = time.Parse(time.RFC3339Nano, received.String)
	}
	if reason.Valid {
		b.RejectReason = reason.String
	}
	return &b, nil
}

// SetBatchStatus 更新采样批状态（integrated/anomaly/duplicate）与拒绝原因。
func (s *SampleStore) SetBatchStatus(id int64, status, reason string) error {
	if _, err := s.db.Exec(`UPDATE sample_batches SET status=?, reject_reason=? WHERE id=?`,
		status, reason, id); err != nil {
		return fmt.Errorf("update batch status: %w", err)
	}
	return nil
}

// BatchesByTrial 返回某试验的采样批（倒序）。
func (s *SampleStore) BatchesByTrial(trialID int64) ([]*model.SampleBatch, error) {
	rows, err := s.db.Query(`SELECT id,trial_id,batch_no,light_source,received_at,status,sample_count,reject_reason
		FROM sample_batches WHERE trial_id=? ORDER BY id DESC`, trialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBatches(rows)
}

// BatchesByTrialAfterID 返回游标之后的采样批（用于恢复积分）。
func (s *SampleStore) BatchesByTrialAfterID(trialID, afterBatchID int64) ([]*model.SampleBatch, error) {
	rows, err := s.db.Query(`SELECT id,trial_id,batch_no,light_source,received_at,status,sample_count,reject_reason
		FROM sample_batches WHERE trial_id=? AND id>? ORDER BY id`, trialID, afterBatchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBatches(rows)
}

func scanBatches(rows *sql.Rows) ([]*model.SampleBatch, error) {
	var out []*model.SampleBatch
	for rows.Next() {
		var b model.SampleBatch
		var received sql.NullString
		var reason sql.NullString
		if err := rows.Scan(&b.ID, &b.TrialID, &b.BatchNo, &b.LightSource, &received,
			&b.Status, &b.SampleCount, &reason); err != nil {
			return nil, err
		}
		if received.Valid {
			b.ReceivedAt, _ = time.Parse(time.RFC3339Nano, received.String)
		}
		if reason.Valid {
			b.RejectReason = reason.String
		}
		out = append(out, &b)
	}
	return out, rows.Err()
}

// InsertPoints 批量插入采样点。
func (s *SampleStore) InsertPoints(points []*model.SamplePoint) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO sample_points(batch_id,coupon_id,lux,duration_hours,spectral_weight,measured_at)
		VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range points {
		if _, err := stmt.Exec(p.BatchID, p.CouponID, p.Lux, p.DurationHours,
			p.SpectralWeight, p.MeasuredAt.Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PointsByBatch 返回某采样批的全部采样点。
func (s *SampleStore) PointsByBatch(batchID int64) ([]*model.SamplePoint, error) {
	rows, err := s.db.Query(`SELECT id,batch_id,coupon_id,lux,duration_hours,spectral_weight,measured_at
		FROM sample_points WHERE batch_id=? ORDER BY id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.SamplePoint
	for rows.Next() {
		var p model.SamplePoint
		var measured string
		if err := rows.Scan(&p.ID, &p.BatchID, &p.CouponID, &p.Lux, &p.DurationHours,
			&p.SpectralWeight, &measured); err != nil {
			return nil, err
		}
		p.MeasuredAt, _ = time.Parse(time.RFC3339Nano, measured)
		out = append(out, &p)
	}
	return out, rows.Err()
}

// isUniqueViolation 判断错误是否为 UNIQUE 约束冲突。
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE") || strings.Contains(msg, "constraint failed")
}
