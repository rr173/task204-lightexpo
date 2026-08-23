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
