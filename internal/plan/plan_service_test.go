package plan

import (
	"testing"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

// newTestService 构造基于内存库的测试服务。
func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	s := New(store.NewArtworkStore(st.DB()), store.NewTrialStore(st.DB()))
	return s, st
}

func TestRegisterArtwork(t *testing.T) {
	s, _ := newTestService(t)
	art, err := s.RegisterArtwork("唐卡", "ACC-1", "纺织品", "丝绸", 2000)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if art.ID == 0 || art.AnnualDoseLimit != 2000 || art.Status != model.ArtworkStatusActive {
		t.Fatalf("unexpected artwork: %+v", art)
	}
	// 空登记号必须拒绝
	if _, err := s.RegisterArtwork("唐卡", "", "纺织品", "丝绸", 2000); err != model.ErrBadRequest {
		t.Fatalf("empty accession should be bad request, got %v", err)
	}
	// 非正限值必须拒绝
	if _, err := s.RegisterArtwork("唐卡", "ACC-2", "纺织品", "丝绸", 0); err != model.ErrBadRequest {
		t.Fatalf("zero limit should be bad request, got %v", err)
	}
}

func TestAddCouponInheritsLimit(t *testing.T) {
	s, _ := newTestService(t)
	art, _ := s.RegisterArtwork("唐卡", "ACC-1", "纺织品", "丝绸", 2000)
	c, err := s.AddCoupon(art.ID, "试片A", "右下", 0)
	if err != nil {
		t.Fatalf("add coupon: %v", err)
	}
	if c.ExposureLimit != 2000 {
		t.Fatalf("coupon should inherit artwork limit, got %.1f", c.ExposureLimit)
	}
	// 覆盖限值
	c2, _ := s.AddCoupon(art.ID, "试片B", "左上", 500)
	if c2.ExposureLimit != 500 {
		t.Fatalf("coupon override should apply, got %.1f", c2.ExposureLimit)
	}
}

func TestCreateTrialRequiresPhases(t *testing.T) {
	s, _ := newTestService(t)
	art, _ := s.RegisterArtwork("唐卡", "ACC-1", "纺织品", "丝绸", 2000)
	if _, err := s.CreateTrial(art.ID, "无阶段试验", nil); err != model.ErrBadRequest {
		t.Fatalf("empty phases should be rejected, got %v", err)
	}
	tr, err := s.CreateTrial(art.ID, "两阶段试验", []PhaseInput{
		{Name: "低照度", TargetDose: 500},
		{Name: "标准", TargetDose: 1200},
	})
	if err != nil {
		t.Fatalf("create trial: %v", err)
	}
	if tr.Status != model.TrialPlanning || tr.CurrentPhase != 1 {
		t.Fatalf("unexpected trial: %+v", tr)
	}
	phases, err := s.Phases(tr.ID)
	if err != nil || len(phases) != 2 {
		t.Fatalf("phases: %v len=%d", err, len(phases))
	}
	if phases[1].Seq != 2 || phases[1].TargetDose != 1200 {
		t.Fatalf("unexpected phase: %+v", phases[1])
	}
}

func TestCreateTrialUnknownArtwork(t *testing.T) {
	s, _ := newTestService(t)
	if _, err := s.CreateTrial(999, "x", []PhaseInput{{Name: "a", TargetDose: 1}}); err != model.ErrNotFound {
		t.Fatalf("unknown artwork should be not found, got %v", err)
	}
}
