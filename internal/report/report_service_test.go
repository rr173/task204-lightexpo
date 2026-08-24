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

// helperReportTrial 建一个完成态试验并发布一份报告，返回已发布报告与试验 ID。
func helperReportTrial(t *testing.T, s *Service, trials *store.TrialStore, artworks *store.ArtworkStore,
	doses *store.DoseStore, name string) (*model.Report, int64) {
	t.Helper()
	artID, err := artworks.Create(&model.Artwork{
		Name: name, AccessionNo: name, AnnualDoseLimit: 1000,
		Status: model.ArtworkStatusActive, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	trialID, err := trials.Create(&model.Trial{
		ArtworkID: artID, Name: name, Status: model.TrialCompleted,
		CurrentPhase: 1, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := doses.UpsertCursor(&model.DoseCursor{TrialID: trialID, AccumulatedDose: 100}); err != nil {
		t.Fatal(err)
	}
	rep, err := s.Generate(trialID, name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Submit(rep.ID); err != nil {
		t.Fatal(err)
	}
	pub, err := s.Publish(rep.ID)
	if err != nil || pub.Status != model.ReportPublished {
		t.Fatalf("publish failed: %+v, %v", pub, err)
	}
	return pub, trialID
}

// TestSupersedeCrossTrialGuard 验证版本替代的归属校验：
// 同试验的新报告可替代旧报告；跨试验的报告不可互相替代。
func TestSupersedeCrossTrialGuard(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	artworks := store.NewArtworkStore(st.DB())
	trials := store.NewTrialStore(st.DB())
	doses := store.NewDoseStore(st.DB())
	s := New(store.NewReportStore(st.DB()), trials, doses, store.NewPauseStore(st.DB()))

	// 两个独立试验，各发布一份报告。
	publishedA, trialA := helperReportTrial(t, s, trials, artworks, doses, "试验A")
	publishedB, trialB := helperReportTrial(t, s, trials, artworks, doses, "试验B")
	if trialA == trialB {
		t.Fatal("两个试验不应同 ID")
	}

	// 1) 跨试验替代必须失败，且不得改变旧报告状态。
	if _, err := s.Supersede(publishedA.ID, publishedB.ID); err != model.ErrForbidden {
		t.Fatalf("跨试验替代应被拒绝，got %v", err)
	}
	if got, err := s.Get(publishedA.ID); err != nil || got.Status != model.ReportPublished {
		t.Fatalf("旧报告状态不应被跨试验替代改动，got %+v err %v", got, err)
	}

	// 2) 跨试验反向同理。
	if _, err := s.Supersede(publishedB.ID, publishedA.ID); err != model.ErrForbidden {
		t.Fatalf("跨试验反向替代应被拒绝，got %v", err)
	}
	if got, err := s.Get(publishedB.ID); err != nil || got.Status != model.ReportPublished {
		t.Fatalf("旧报告状态不应被跨试验替代改动，got %+v err %v", got, err)
	}

	// 3) 同试验：用更新的版本替代旧版本应成功，旧报告进入 superseded。
	newRep, err := s.Generate(trialA, "试验A二版")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Supersede(publishedA.ID, newRep.ID); err != nil {
		t.Fatalf("同试验替代应成功，got %v", err)
	}
	if got, err := s.Get(publishedA.ID); err != nil || got.Status != model.ReportSuperseded {
		t.Fatalf("旧报告应被替代为 superseded，got %+v err %v", got, err)
	}
}
