package report

import (
	"strings"
	"testing"
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

func TestReportLifecycleAndSealedImmutability(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	artworks := store.NewArtworkStore(st.DB())
	artID, err := artworks.Create(&model.Artwork{
		Name: "报告测试藏品", AccessionNo: "REPORT-1", AnnualDoseLimit: 1000,
		Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{
		ArtworkID: artID, Name: "报告测试", Status: model.TrialCompleted,
		CurrentPhase: 1, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	doses := store.NewDoseStore(st.DB())
	if err := doses.UpsertCursor(&model.DoseCursor{TrialID: trialID, AccumulatedDose: 240}); err != nil {
		t.Fatal(err)
	}
	s := New(store.NewReportStore(st.DB()), trials, doses, store.NewPauseStore(st.DB()))
	rep, err := s.Generate(trialID, "初版报告")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rep.ContentJSON, "240") {
		t.Fatalf("report snapshot misses accumulated dose: %s", rep.ContentJSON)
	}
	if _, err := s.Submit(rep.ID); err != nil {
		t.Fatal(err)
	}
	published, err := s.Publish(rep.ID)
	if err != nil || published.Status != model.ReportPublished {
		t.Fatalf("publish failed: %+v, %v", published, err)
	}
	if err := trials.SetStatus(trialID, model.TrialSealed, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Generate(trialID, "不应覆盖"); err != model.ErrTrialSealed {
		t.Fatalf("sealed trial should reject a new report, got %v", err)
	}
}

// TestPublishRejectsDraftWithoutReview 钉住报告状态机的前置条件：
// 草稿不可绕过 Submit 复核直接发布，已发布/已替代亦不可重复发布。
func TestPublishRejectsDraftWithoutReview(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	artworks := store.NewArtworkStore(st.DB())
	artID, err := artworks.Create(&model.Artwork{
		Name: "草稿发布前置条件", AccessionNo: "REPORT-DRAFT", AnnualDoseLimit: 1000,
		Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	trials := store.NewTrialStore(st.DB())
	trialID, err := trials.Create(&model.Trial{
		ArtworkID: artID, Name: "草稿前置条件", Status: model.TrialCompleted,
		CurrentPhase: 1, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	doses := store.NewDoseStore(st.DB())
	if err := doses.UpsertCursor(&model.DoseCursor{TrialID: trialID, AccumulatedDose: 120}); err != nil {
		t.Fatal(err)
	}
	s := New(store.NewReportStore(st.DB()), trials, doses, store.NewPauseStore(st.DB()))
	rep, err := s.Generate(trialID, "草稿报告")
	if err != nil {
		t.Fatal(err)
	}
	// 草稿直接发布必须被拒：须先经复核。
	if _, err := s.Publish(rep.ID); err != model.ErrForbidden {
		t.Fatalf("draft should require review before publish, got %v", err)
	}
	// 提交复核后即可正常发布。
	if _, err := s.Submit(rep.ID); err != nil {
		t.Fatal(err)
	}
	published, err := s.Publish(rep.ID)
	if err != nil || published.Status != model.ReportPublished {
		t.Fatalf("publish after review failed: %+v, %v", published, err)
	}
	// 已发布不可重复发布。
	if _, err := s.Publish(rep.ID); err != model.ErrForbidden {
		t.Fatalf("published report should not be re-published, got %v", err)
	}
}
