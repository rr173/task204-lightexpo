package control

import (
	"errors"
	"sync"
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

// TestConcurrentPauseSingleEvent 验证：多个并发请求同时暂停同一运行中的
// 试验时，系统只接受一次暂停、只记录一条暂停事件。
func TestConcurrentPauseSingleEvent(t *testing.T) {
	s, trials, trialID := newControlFixture(t)
	if err := s.Start(trialID); err != nil {
		t.Fatal(err)
	}

	const n = 32
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		ok       int
		rejected int
		other    int
	)
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			_, err := s.Pause(trialID, "并发暂停")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, model.ErrConflict), errors.Is(err, model.ErrForbidden):
				// 并发竞态的两种合法拒绝：要么状态已抢先翻为 paused（ErrForbidden），
				// 要么条件转换受影响 0 行（ErrConflict）。任一都表示本次暂停未生效。
				rejected++
			default:
				other++
			}
		}()
	}
	wg.Wait()

	if ok != 1 {
		t.Fatalf("exactly one concurrent pause should succeed, got ok=%d rejected=%d other=%d", ok, rejected, other)
	}
	if ok+rejected+other != n {
		t.Fatalf("lost requests: ok=%d rejected=%d other=%d total=%d", ok, rejected, other, n)
	}
	if other != 0 {
		t.Fatalf("unexpected error kind from concurrent pause, got other=%d", other)
	}

	// 状态已转为 paused。
	tr, err := trials.GetByID(trialID)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Status != model.TrialPaused {
		t.Fatalf("trial should be paused, got %s", tr.Status)
	}
	// 恰好一条暂停事件。
	events, err := s.Pauses(trialID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("exactly one pause event expected, got %d", len(events))
	}
}

// TestPauseRejectsNonRunning 验证：非 running 状态的试验暂停被拒。
func TestPauseRejectsNonRunning(t *testing.T) {
	s, _, trialID := newControlFixture(t)
	// planning 状态暂停应被拒。
	if _, err := s.Pause(trialID, "不应成功"); err != model.ErrForbidden {
		t.Fatalf("pause on planning trial should be forbidden, got %v", err)
	}
}
