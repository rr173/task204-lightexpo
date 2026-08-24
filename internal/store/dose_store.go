package store

import (
	"database/sql"
	"fmt"
	"time"

	"task204-lightexpo/internal/model"
)

// DoseStore 管理剂量积分游标与积分明细的持久化。
type DoseStore struct{ db *sql.DB }

// NewDoseStore 构造剂量存储。
func NewDoseStore(db *sql.DB) *DoseStore { return &DoseStore{db: db} }

// GetCursor 读取试验的积分游标；不存在时返回零游标（不报错）。
func (d *DoseStore) GetCursor(trialID int64) (*model.DoseCursor, error) {
	row := d.db.QueryRow(`SELECT trial_id,last_batch_id,last_sample_id,accumulated_dose,last_integrated_at
		FROM dose_cursors WHERE trial_id=?`, trialID)
	var c model.DoseCursor
	var lastIntegrated sql.NullString
	if err := row.Scan(&c.TrialID, &c.LastBatchID, &c.LastSampleID, &c.AccumulatedDose, &lastIntegrated); err != nil {
		if err == sql.ErrNoRows {
			return &model.DoseCursor{TrialID: trialID}, nil
		}
		return nil, err
	}
	if lastIntegrated.Valid {
		c.LastIntegratedAt, _ = time.Parse(time.RFC3339Nano, lastIntegrated.String)
	}
	return &c, nil
}

// UpsertCursor 更新游标（不存在则插入）。
func (d *DoseStore) UpsertCursor(c *model.DoseCursor) error {
	_, err := d.db.Exec(`
		INSERT INTO dose_cursors(trial_id,last_batch_id,last_sample_id,accumulated_dose,last_integrated_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(trial_id) DO UPDATE SET
			last_batch_id=excluded.last_batch_id,
			last_sample_id=excluded.last_sample_id,
			accumulated_dose=excluded.accumulated_dose,
			last_integrated_at=excluded.last_integrated_at`,
		c.TrialID, c.LastBatchID, c.LastSampleID, c.AccumulatedDose,
		formatTimeOrEmpty(c.LastIntegratedAt))
	if err != nil {
		return fmt.Errorf("upsert dose cursor: %w", err)
	}
	return nil
}

// AppendLedger 追加一条剂量积分明细。
func (d *DoseStore) AppendLedger(e *model.DoseLedgerEntry) error {
	_, err := d.db.Exec(
		`INSERT INTO dose_ledger(trial_id,batch_id,coupon_id,delta_dose,phase_seq,recorded_at)
		 VALUES(?,?,?,?,?,?)`,
		e.TrialID, e.BatchID, e.CouponID, e.DeltaDose, e.PhaseSeq,
		e.RecordedAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("append dose ledger: %w", err)
	}
	return nil
}

// LedgerByTrial 返回某试验的积分明细（正序）。
func (d *DoseStore) LedgerByTrial(trialID int64) ([]*model.DoseLedgerEntry, error) {
	rows, err := d.db.Query(`SELECT id,trial_id,batch_id,coupon_id,delta_dose,phase_seq,recorded_at
		FROM dose_ledger WHERE trial_id=? ORDER BY id`, trialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.DoseLedgerEntry
	for rows.Next() {
		var e model.DoseLedgerEntry
		var recorded string
		if err := rows.Scan(&e.ID, &e.TrialID, &e.BatchID, &e.CouponID, &e.DeltaDose,
			&e.PhaseSeq, &recorded); err != nil {
			return nil, err
		}
		e.RecordedAt, _ = time.Parse(time.RFC3339Nano, recorded)
		out = append(out, &e)
	}
	return out, rows.Err()
}

// PauseStore 管理暂停事件的持久化。
type PauseStore struct{ db *sql.DB }

// NewPauseStore 构造暂停存储。
func NewPauseStore(db *sql.DB) *PauseStore { return &PauseStore{db: db} }

// Insert 记录暂停事件。
func (p *PauseStore) Insert(e *model.PauseEvent) (int64, error) {
	return p.InsertTx(p.db, e)
}

// InsertTx 在给定事务中记录暂停事件，便于与状态转换等操作同事务提交。
func (p *PauseStore) InsertTx(db execer, e *model.PauseEvent) (int64, error) {
	res, err := db.Exec(
		`INSERT INTO pause_events(trial_id,reason,paused_at,resumed_at) VALUES(?,?,?,?)`,
		e.TrialID, e.Reason, e.PausedAt.Format(time.RFC3339Nano),
		formatTimeOrEmpty(e.ResumedAt))
	if err != nil {
		return 0, fmt.Errorf("insert pause event: %w", err)
	}
	return res.LastInsertId()
}

// SetResumed 更新暂停事件的恢复时间。
func (p *PauseStore) SetResumed(id int64, at time.Time) error {
	if _, err := p.db.Exec(`UPDATE pause_events SET resumed_at=? WHERE id=?`,
		at.Format(time.RFC3339Nano), id); err != nil {
		return fmt.Errorf("set resume: %w", err)
	}
	return nil
}

// ListByTrial 返回某试验的暂停事件（倒序）。
func (p *PauseStore) ListByTrial(trialID int64) ([]*model.PauseEvent, error) {
	rows, err := p.db.Query(`SELECT id,trial_id,reason,paused_at,resumed_at
		FROM pause_events WHERE trial_id=? ORDER BY id DESC`, trialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.PauseEvent
	for rows.Next() {
		var e model.PauseEvent
		var paused, resumed string
		if err := rows.Scan(&e.ID, &e.TrialID, &e.Reason, &paused, &resumed); err != nil {
			return nil, err
		}
		e.PausedAt, _ = time.Parse(time.RFC3339Nano, paused)
		if resumed != "" {
			e.ResumedAt, _ = time.Parse(time.RFC3339Nano, resumed)
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

// OverLimitStore 管理超限复核记录的持久化。
type OverLimitStore struct{ db *sql.DB }

// NewOverLimitStore 构造超限复核存储。
func NewOverLimitStore(db *sql.DB) *OverLimitStore { return &OverLimitStore{db: db} }

// Insert 记录一次超限复核。
func (o *OverLimitStore) Insert(r *model.OverLimitReview) (int64, error) {
	res, err := o.db.Exec(
		`INSERT INTO overlimit_reviews(trial_id,reviewer,note,action,reviewed_at) VALUES(?,?,?,?,?)`,
		r.TrialID, r.Reviewer, r.Note, r.Action, r.ReviewedAt.Format(time.RFC3339Nano))
	if err != nil {
		return 0, fmt.Errorf("insert overlimit review: %w", err)
	}
	return res.LastInsertId()
}

// ListByTrial 返回某试验的复核记录（倒序）。
func (o *OverLimitStore) ListByTrial(trialID int64) ([]*model.OverLimitReview, error) {
	rows, err := o.db.Query(`SELECT id,trial_id,reviewer,note,action,reviewed_at
		FROM overlimit_reviews WHERE trial_id=? ORDER BY id DESC`, trialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.OverLimitReview
	for rows.Next() {
		var r model.OverLimitReview
		var reviewed string
		if err := rows.Scan(&r.ID, &r.TrialID, &r.Reviewer, &r.Note, &r.Action, &reviewed); err != nil {
			return nil, err
		}
		r.ReviewedAt, _ = time.Parse(time.RFC3339Nano, reviewed)
		out = append(out, &r)
	}
	return out, rows.Err()
}

// ReportStore 管理报告的持久化。
type ReportStore struct{ db *sql.DB }

// NewReportStore 构造报告存储。
func NewReportStore(db *sql.DB) *ReportStore { return &ReportStore{db: db} }

// Insert 插入报告（版本号由调用方提供）。
func (r *ReportStore) Insert(rep *model.Report) (int64, error) {
	res, err := r.db.Exec(
		`INSERT INTO reports(trial_id,version,status,summary,content_json,created_at,published_at)
		 VALUES(?,?,?,?,?,?,?)`,
		rep.TrialID, rep.Version, rep.Status, rep.Summary, rep.ContentJSON,
		rep.CreatedAt.Format(time.RFC3339Nano), formatTimeOrEmpty(rep.PublishedAt))
	if err != nil {
		return 0, fmt.Errorf("insert report: %w", err)
	}
	return res.LastInsertId()
}

// GetByID 读取报告。
func (r *ReportStore) GetByID(id int64) (*model.Report, error) {
	row := r.db.QueryRow(`SELECT id,trial_id,version,status,summary,content_json,created_at,published_at
		FROM reports WHERE id=?`, id)
	var rep model.Report
	var created, published string
	if err := row.Scan(&rep.ID, &rep.TrialID, &rep.Version, &rep.Status, &rep.Summary,
		&rep.ContentJSON, &created, &published); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	rep.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if published != "" {
		rep.PublishedAt, _ = time.Parse(time.RFC3339Nano, published)
	}
	return &rep, nil
}

// ListByTrial 返回某试验的报告（版本倒序）。
func (r *ReportStore) ListByTrial(trialID int64) ([]*model.Report, error) {
	rows, err := r.db.Query(`SELECT id,trial_id,version,status,summary,content_json,created_at,published_at
		FROM reports WHERE trial_id=? ORDER BY version DESC`, trialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Report
	for rows.Next() {
		var rep model.Report
		var created, published string
		if err := rows.Scan(&rep.ID, &rep.TrialID, &rep.Version, &rep.Status, &rep.Summary,
			&rep.ContentJSON, &created, &published); err != nil {
			return nil, err
		}
		rep.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if published != "" {
			rep.PublishedAt, _ = time.Parse(time.RFC3339Nano, published)
		}
		out = append(out, &rep)
	}
	return out, rows.Err()
}

// LatestVersion 返回某试验的最新报告版本号（0 表示无报告）。
func (r *ReportStore) LatestVersion(trialID int64) (int, error) {
	var v sql.NullInt64
	if err := r.db.QueryRow(`SELECT MAX(version) FROM reports WHERE trial_id=?`, trialID).Scan(&v); err != nil {
		return 0, err
	}
	if !v.Valid {
		return 0, nil
	}
	return int(v.Int64), nil
}

// SetStatus 更新报告状态。
func (r *ReportStore) SetStatus(id int64, status, publishedAt string) error {
	if _, err := r.db.Exec(`UPDATE reports SET status=?, published_at=? WHERE id=?`,
		status, publishedAt, id); err != nil {
		return fmt.Errorf("update report status: %w", err)
	}
	return nil
}

// formatTimeOrEmpty 序列化时间；零值返回空串。
func formatTimeOrEmpty(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339Nano)
}
