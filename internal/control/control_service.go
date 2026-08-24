// Package control 处理试验的状态流转：启动、暂停、恢复、终止、封存与超限复核。
package control

import (
	"database/sql"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

// Service 是试验控制服务。
type Service struct {
	trials *store.TrialStore
	pauses *store.PauseStore
	limits *store.OverLimitStore

	// db 用于开启事务，使状态转换与副作用（如暂停事件）同事务原子提交。
	db *sql.DB
}

// New 构造控制服务。
func New(trials *store.TrialStore, pauses *store.PauseStore,
	limits *store.OverLimitStore) *Service {
	return &Service{trials: trials, pauses: pauses, limits: limits, db: trials.DB()}
}

// Start 启动试验：planning → running。
func (s *Service) Start(trialID int64) error {
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return err
	}
	if tr.Status != model.TrialPlanning {
		return model.ErrForbidden
	}
	return s.trials.SetStatus(trialID, model.TrialRunning, time.Now().UTC().Format(time.RFC3339Nano))
}

// Pause 暂停试验：running → paused，记录暂停原因。
//
// 并发安全：状态转换与暂停事件插入在同一事务内完成，且状态转换是
// 条件 UPDATE（仅当当前状态为 running 时才改为 paused）。多个并发
// 请求中，只有一个能把 running 改为 paused 并提交暂停事件；其余
// 被拒绝——读到的状态已非 running 时返回 ErrForbidden，或条件转换
// 受影响 0 行时返回 ErrConflict。因此同一试验在 running 期间只会被
// 暂停一次、只记录一条暂停事件。
func (s *Service) Pause(trialID int64, reason string) (*model.PauseEvent, error) {
	if reason == "" {
		return nil, model.ErrBadRequest
	}
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return nil, err
	}
	if tr.Status != model.TrialRunning {
		return nil, model.ErrForbidden
	}
	ev := &model.PauseEvent{
		TrialID:  trialID,
		Reason:   reason,
		PausedAt: time.Now().UTC(),
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// 原子条件转换 running → paused：并发请求中仅一个能成功，其余冲突。
	if err := s.trials.TransitionStatusTx(tx, trialID,
		model.TrialRunning, model.TrialPaused, ""); err != nil {
		return nil, err
	}
	id, err := s.pauses.InsertTx(tx, ev)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	ev.ID = id
	return ev, nil
}

// Resume 恢复试验：paused → running，回填恢复时间。
func (s *Service) Resume(trialID int64) error {
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return err
	}
	if tr.Status != model.TrialPaused {
		return model.ErrForbidden
	}
	events, err := s.pauses.ListByTrial(trialID)
	if err != nil {
		return err
	}
	// 找到最近一条未恢复的暂停事件。
	for _, e := range events {
		if e.ResumedAt.IsZero() {
			if err := s.pauses.SetResumed(e.ID, time.Now().UTC()); err != nil {
				return err
			}
			break
		}
	}
	return s.trials.SetStatus(trialID, model.TrialRunning, "")
}

// OverLimit 将试验置为超限状态：running/paused → over_limit。
func (s *Service) OverLimit(trialID int64) error {
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return err
	}
	if tr.Status != model.TrialRunning && tr.Status != model.TrialPaused {
		return model.ErrForbidden
	}
	return s.trials.SetStatus(trialID, model.TrialOverLimit, "")
}

// ReviewOverLimit 记录超限复核。
//
// 超限后唯一允许的写操作：复核人给出 hold（保持超限观察）或
// terminate（同意终止）结论。试验不会被自动恢复曝光。
func (s *Service) ReviewOverLimit(trialID int64, reviewer, note, action string) (*model.OverLimitReview, error) {
	if reviewer == "" {
		return nil, model.ErrBadRequest
	}
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return nil, err
	}
	if tr.Status != model.TrialOverLimit {
		return nil, model.ErrForbidden
	}
	if action != model.ReviewActionHold && action != model.ReviewActionTerminate {
		return nil, model.ErrBadRequest
	}
	r := &model.OverLimitReview{
		TrialID:    trialID,
		Reviewer:   reviewer,
		Note:       note,
		Action:     action,
		ReviewedAt: time.Now().UTC(),
	}
	id, err := s.limits.Insert(r)
	if err != nil {
		return nil, err
	}
	r.ID = id
	return r, nil
}

// Terminate 终止试验：running/paused/over_limit → completed。
// 超限试验必须已有至少一条复核记录才能终止。
func (s *Service) Terminate(trialID int64) error {
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return err
	}
	switch tr.Status {
	case model.TrialRunning, model.TrialPaused:
		return s.trials.SetStatus(trialID, model.TrialCompleted, time.Now().UTC().Format(time.RFC3339Nano))
	case model.TrialOverLimit:
		reviews, err := s.limits.ListByTrial(trialID)
		if err != nil {
			return err
		}
		if len(reviews) == 0 {
			return model.ErrForbidden // 未复核，不允许自动结束
		}
		return s.trials.SetStatus(trialID, model.TrialCompleted, time.Now().UTC().Format(time.RFC3339Nano))
	default:
		return model.ErrForbidden
	}
}

// Seal 封存试验：completed → sealed。封存后不可再写入采样。
func (s *Service) Seal(trialID int64) error {
	tr, err := s.trials.GetByID(trialID)
	if err != nil {
		return err
	}
	if tr.Status != model.TrialCompleted {
		return model.ErrForbidden
	}
	return s.trials.SetStatus(trialID, model.TrialSealed, time.Now().UTC().Format(time.RFC3339Nano))
}

// Pauses 列出试验的暂停事件。
func (s *Service) Pauses(trialID int64) ([]*model.PauseEvent, error) {
	return s.pauses.ListByTrial(trialID)
}

// Reviews 列出试验的超限复核记录。
func (s *Service) Reviews(trialID int64) ([]*model.OverLimitReview, error) {
	return s.limits.ListByTrial(trialID)
}
