package control

import (
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func newControlFixture(t *testing.T) (*Service, *store.TrialStore, int64) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	artworks := store.NewArtworkStore(st.DB())
	artID, err := artworks.Create(&model.Artwork{
		Name: "控制测试藏品", AccessionNo: "CTRL-1", AnnualDoseLimit: 1000,
		Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{
		ArtworkID: artID, Name: "控制测试", Status: model.TrialPlanning,
		CurrentPhase: 1, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return New(trials, store.NewPauseStore(st.DB()), store.NewOverLimitStore(st.DB())), trials, trialID
}

func TestPauseResumeAndOverLimitReviewGuard(t *testing.T) {
	s, trials, trialID := newControlFixture(t)
	if err := s.Start(trialID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pause(trialID, "更换光源"); err != nil {
		t.Fatal(err)
	}
	if err := s.Resume(trialID); err != nil {
		t.Fatal(err)
	}
	tr, err := trials.GetByID(trialID)
	if err != nil || tr.Status != model.TrialRunning {
		t.Fatalf("trial should resume to running: %+v, %v", tr, err)
	}
	if err := s.OverLimit(trialID); err != nil {
		t.Fatal(err)
	}
	if err := s.Terminate(trialID); err != model.ErrForbidden {
		t.Fatalf("unreviewed over-limit trial should be guarded, got %v", err)
	}
	if _, err := s.ReviewOverLimit(trialID, "reviewer-1", "确认超限", model.ReviewActionTerminate); err != nil {
		t.Fatal(err)
	}
	if err := s.Terminate(trialID); err != nil {
		t.Fatal(err)
	}
}

// TestOverLimitReviewHoldBlocksTermination 验证 hold（保持超限观察）复核
// 只能保留 over_limit，不得被用于终止；只有 terminate 复核才允许终止。
func TestOverLimitReviewHoldBlocksTermination(t *testing.T) {
	s, trials, trialID := newControlFixture(t)
	if err := s.Start(trialID); err != nil {
		t.Fatal(err)
	}
	if err := s.OverLimit(trialID); err != nil {
		t.Fatal(err)
	}

	// hold 复核：试验必须停留在 over_limit。
	review, err := s.ReviewOverLimit(trialID, "reviewer-1", "继续观察", model.ReviewActionHold)
	if err != nil {
		t.Fatalf("hold review: %v", err)
	}
	if review.Action != model.ReviewActionHold {
		t.Fatalf("hold review action must be preserved, got %s", review.Action)
	}
	tr, err := trials.GetByID(trialID)
	if err != nil || tr.Status != model.TrialOverLimit {
		t.Fatalf("hold review must keep trial over_limit, got status=%s err=%v", tr.Status, err)
	}
	if err := s.Terminate(trialID); err != model.ErrForbidden {
		t.Fatalf("hold review must block terminate, got %v", err)
	}

	// 复核记录读回后 action 仍应为 hold（不得被存储层改写为 terminate）。
	reviews, err := s.Reviews(trialID)
	if err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 1 || reviews[0].Action != model.ReviewActionHold {
		t.Fatalf("stored review action = %q, want hold", reviews[0].Action)
	}

	// 改判为 terminate 复核后，终止才被允许。
	if _, err := s.ReviewOverLimit(trialID, "reviewer-2", "同意终止", model.ReviewActionTerminate); err != nil {
		t.Fatal(err)
	}
	if err := s.Terminate(trialID); err != nil {
		t.Fatalf("terminate review should allow terminate, got %v", err)
	}
}
