package store

import (
	"database/sql"
	"fmt"
	"time"

	"task204-lightexpo/internal/model"
)

// execer 抽象 *sql.DB 与 *sql.Tx 共同的 Exec 能力，使状态转换等
// 原子操作既可在 DB 上独立执行，也可在事务中执行。
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// LightSourceStore 管理光源配置的持久化。
type LightSourceStore struct{ db *sql.DB }

// NewLightSourceStore 构造光源存储。
func NewLightSourceStore(db *sql.DB) *LightSourceStore { return &LightSourceStore{db: db} }

// Create 插入光源配置。
func (l *LightSourceStore) Create(src *model.LightSource) (int64, error) {
	res, err := l.db.Exec(
		`INSERT INTO light_sources(name, source_type, color_temp_k, default_weight, status, created_at)
		 VALUES(?,?,?,?,?,?)`,
		src.Name, src.SourceType, src.ColorTempK, src.DefaultWeight, src.Status,
		src.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return 0, fmt.Errorf("insert light source: %w", err)
	}
	return res.LastInsertId()
}

// GetByID 读取光源配置。
func (l *LightSourceStore) GetByID(id int64) (*model.LightSource, error) {
	row := l.db.QueryRow(`SELECT id,name,source_type,color_temp_k,default_weight,status,created_at
		FROM light_sources WHERE id=?`, id)
	var s model.LightSource
	var created string
	if err := row.Scan(&s.ID, &s.Name, &s.SourceType, &s.ColorTempK, &s.DefaultWeight, &s.Status, &created); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	s.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return &s, nil
}

// List 返回全部光源。
func (l *LightSourceStore) List() ([]*model.LightSource, error) {
	rows, err := l.db.Query(`SELECT id,name,source_type,color_temp_k,default_weight,status,created_at
		FROM light_sources ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.LightSource
	for rows.Next() {
		var s model.LightSource
		var created string
		if err := rows.Scan(&s.ID, &s.Name, &s.SourceType, &s.ColorTempK, &s.DefaultWeight, &s.Status, &created); err != nil {
			return nil, err
		}
		s.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, &s)
	}
	return out, rows.Err()
}

// SetStatus 更新光源状态（草稿/生效/停用）。
func (l *LightSourceStore) SetStatus(id int64, status string) error {
	res, err := l.db.Exec(`UPDATE light_sources SET status=? WHERE id=?`, status, id)
	if err != nil {
		return fmt.Errorf("update light source status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// TrialStore 管理试验与阶段的持久化。
type TrialStore struct{ db *sql.DB }

// NewTrialStore 构造试验存储。
func NewTrialStore(db *sql.DB) *TrialStore { return &TrialStore{db: db} }

// DB 暴露底层句柄，供编排层（如控制服务）开启事务，使状态转换与
// 副作用在同一事务内原子提交。
func (t *TrialStore) DB() *sql.DB { return t.db }

// Create 创建试验（初始 planning 状态、当前阶段 1）。
func (t *TrialStore) Create(tr *model.Trial) (int64, error) {
	res, err := t.db.Exec(
		`INSERT INTO trials(artwork_id, name, status, current_phase, created_at)
		 VALUES(?,?,?,?,?)`,
		tr.ArtworkID, tr.Name, tr.Status, tr.CurrentPhase, tr.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return 0, fmt.Errorf("insert trial: %w", err)
	}
	return res.LastInsertId()
}

// GetByID 读取试验。
func (t *TrialStore) GetByID(id int64) (*model.Trial, error) {
	row := t.db.QueryRow(`SELECT id,artwork_id,name,status,current_phase,started_at,completed_at,sealed_at,created_at
		FROM trials WHERE id=?`, id)
	var tr model.Trial
	var started, completed, sealed, created sql.NullString
	if err := row.Scan(&tr.ID, &tr.ArtworkID, &tr.Name, &tr.Status, &tr.CurrentPhase,
		&started, &completed, &sealed, &created); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	if started.Valid {
		tr.StartedAt, _ = time.Parse(time.RFC3339Nano, started.String)
	}
	if completed.Valid {
		tr.CompletedAt, _ = time.Parse(time.RFC3339Nano, completed.String)
	}
	if sealed.Valid {
		tr.SealedAt, _ = time.Parse(time.RFC3339Nano, sealed.String)
	}
	tr.CreatedAt, _ = time.Parse(time.RFC3339Nano, created.String)
	return &tr, nil
}

// List 返回全部试验。
func (t *TrialStore) List() ([]*model.Trial, error) {
	rows, err := t.db.Query(`SELECT id,artwork_id,name,status,current_phase,started_at,completed_at,sealed_at,created_at
		FROM trials ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Trial
	for rows.Next() {
		var tr model.Trial
		var started, completed, sealed, created sql.NullString
		if err := rows.Scan(&tr.ID, &tr.ArtworkID, &tr.Name, &tr.Status, &tr.CurrentPhase,
			&started, &completed, &sealed, &created); err != nil {
			return nil, err
		}
		if started.Valid {
			tr.StartedAt, _ = time.Parse(time.RFC3339Nano, started.String)
		}
		if completed.Valid {
			tr.CompletedAt, _ = time.Parse(time.RFC3339Nano, completed.String)
		}
		if sealed.Valid {
			tr.SealedAt, _ = time.Parse(time.RFC3339Nano, sealed.String)
		}
		tr.CreatedAt, _ = time.Parse(time.RFC3339Nano, created.String)
		out = append(out, &tr)
	}
	return out, rows.Err()
}

// SetStatus 更新试验状态与时间戳。
func (t *TrialStore) SetStatus(id int64, status, at string) error {
	var res sql.Result
	var err error
	switch status {
	case model.TrialRunning:
		res, err = t.db.Exec(`UPDATE trials SET status=?, started_at=? WHERE id=?`, status, at, id)
	case model.TrialCompleted:
		res, err = t.db.Exec(`UPDATE trials SET status=?, completed_at=? WHERE id=?`, status, at, id)
	case model.TrialSealed:
		res, err = t.db.Exec(`UPDATE trials SET status=?, sealed_at=? WHERE id=?`, status, at, id)
	default:
		res, err = t.db.Exec(`UPDATE trials SET status=? WHERE id=?`, status, id)
	}
	if err != nil {
		return fmt.Errorf("update trial status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// TransitionStatus 原子地转换试验状态：仅当当前状态等于 from 时，
// 才更新为 to（并按目标状态写入对应时间戳）。受影响行数为 0 时返回
// ErrConflict，表示并发请求已抢先转换（或试验不存在/状态不符）。
//
// 数据库串行化并发写：同一试验上多个并发调用中，只有一个能把
// from 改为 to；其余读到目标行状态已变而受影响 0 行，安全失败。
// 在事务中执行可让状态转换与副作用（如插入暂停事件）一同提交。
func (t *TrialStore) TransitionStatus(id int64, from, to, at string) error {
	return t.TransitionStatusTx(t.db, id, from, to, at)
}

// TransitionStatusTx 是 TransitionStatus 的事务版本，在给定 tx 上执行，
// 便于与同事务内的其他写入（暂停事件插入）一起原子提交或回滚。
func (t *TrialStore) TransitionStatusTx(db execer, id int64, from, to, at string) error {
	var (
		res sql.Result
		err error
	)
	switch to {
	case model.TrialRunning:
		res, err = db.Exec(`UPDATE trials SET status=?, started_at=? WHERE id=? AND status=?`, to, at, id, from)
	case model.TrialCompleted:
		res, err = db.Exec(`UPDATE trials SET status=?, completed_at=? WHERE id=? AND status=?`, to, at, id, from)
	case model.TrialSealed:
		res, err = db.Exec(`UPDATE trials SET status=?, sealed_at=? WHERE id=? AND status=?`, to, at, id, from)
	default:
		res, err = db.Exec(`UPDATE trials SET status=? WHERE id=? AND status=?`, to, id, from)
	}
	if err != nil {
		return fmt.Errorf("transition trial status: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("transition trial status: %w", err)
	}
	if n == 0 {
		// 行不存在，或当前状态已非 from（并发已抢先转换）。区分二者无意义：
		// 调用方都应得到"冲突"语义——转换未发生。
		return model.ErrConflict
	}
	return nil
}

// AdvancePhase 推进试验当前阶段序号。
func (t *TrialStore) AdvancePhase(id int64, seq int) error {
	if _, err := t.db.Exec(`UPDATE trials SET current_phase=? WHERE id=?`, seq, id); err != nil {
		return fmt.Errorf("advance trial phase: %w", err)
	}
	return nil
}

// InsertPhase 插入试验阶段。
func (t *TrialStore) InsertPhase(p *model.TrialPhase) (int64, error) {
	res, err := t.db.Exec(
		`INSERT INTO trial_phases(trial_id, seq, name, target_dose, created_at) VALUES(?,?,?,?,?)`,
		p.TrialID, p.Seq, p.Name, p.TargetDose, p.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return 0, fmt.Errorf("insert trial phase: %w", err)
	}
	return res.LastInsertId()
}

// PhasesByTrial 返回某试验的全部阶段（按序号升序）。
func (t *TrialStore) PhasesByTrial(trialID int64) ([]*model.TrialPhase, error) {
	rows, err := t.db.Query(`SELECT id,trial_id,seq,name,target_dose,created_at
		FROM trial_phases WHERE trial_id=? ORDER BY seq`, trialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.TrialPhase
	for rows.Next() {
		var p model.TrialPhase
		var created string
		if err := rows.Scan(&p.ID, &p.TrialID, &p.Seq, &p.Name, &p.TargetDose, &created); err != nil {
			return nil, err
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, &p)
	}
	return out, rows.Err()
}
