// Package plan 管理试验计划：藏品/试片登记、试验创建与阶段编排。
package plan

import (
	"time"

	"task204-lightexpo/internal/model"
	"task204-lightexpo/internal/store"
)

// Service 提供试验计划的编排能力。
type Service struct {
	artworks *store.ArtworkStore
	trials   *store.TrialStore
}

// New 构造计划服务。
func New(artworks *store.ArtworkStore, trials *store.TrialStore) *Service {
	return &Service{artworks: artworks, trials: trials}
}

// RegisterArtwork 登记藏品。要求名称、登记号非空，年度剂量限值必须为正。
func (s *Service) RegisterArtwork(name, accessionNo, category, material string, annualLimit float64) (*model.Artwork, error) {
	if name == "" || accessionNo == "" {
		return nil, model.ErrBadRequest
	}
	if annualLimit <= 0 {
		return nil, model.ErrBadRequest
	}
	art := &model.Artwork{
		Name:            name,
		AccessionNo:     accessionNo,
		Category:        category,
		Material:        material,
		AnnualDoseLimit: annualLimit,
		Status:          model.ArtworkStatusActive,
		CreatedAt:       time.Now().UTC(),
	}
	id, err := s.artworks.Create(art)
	if err != nil {
		return nil, err
	}
	return s.artworks.GetByID(id)
}

// AddCoupon 为藏品登记试片。试片剂量限值继承藏品年度限值（可覆盖）。
func (s *Service) AddCoupon(artworkID int64, name, location string, limitOverride float64) (*model.Coupon, error) {
	art, err := s.artworks.GetByID(artworkID)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, model.ErrBadRequest
	}
	limit := art.AnnualDoseLimit
	if limitOverride > 0 {
		limit = limitOverride
	}
	c := &model.Coupon{
		ArtworkID:     artworkID,
		Name:          name,
		Location:      location,
		ExposureLimit: limit,
		CreatedAt:     time.Now().UTC(),
	}
	id, err := s.artworks.InsertCoupon(c)
	if err != nil {
		return nil, err
	}
	return s.artworks.GetCoupon(id)
}

// CreateTrial 创建试验计划（planning 状态），并绑定初始阶段集合。
// 阶段按 seq 升序，targetDose 为该阶段的目标剂量；试验按阶段推进游标。
func (s *Service) CreateTrial(artworkID int64, name string, phases []PhaseInput) (*model.Trial, error) {
	if _, err := s.artworks.GetByID(artworkID); err != nil {
		return nil, err
	}
	if name == "" || len(phases) == 0 {
		return nil, model.ErrBadRequest
	}
	tr := &model.Trial{
		ArtworkID:    artworkID,
		Name:         name,
		Status:       model.TrialPlanning,
		CurrentPhase: 1,
		CreatedAt:    time.Now().UTC(),
	}
	trialID, err := s.trials.Create(tr)
	if err != nil {
		return nil, err
	}
	for i, p := range phases {
		if p.TargetDose < 0 {
			return nil, model.ErrBadRequest
		}
		phase := &model.TrialPhase{
			TrialID:    trialID,
			Seq:        i + 1,
			Name:       p.Name,
			TargetDose: p.TargetDose,
			CreatedAt:  time.Now().UTC(),
		}
		if _, err := s.trials.InsertPhase(phase); err != nil {
			return nil, err
		}
	}
	return s.trials.GetByID(trialID)
}

// PhaseInput 是创建试验时的阶段输入。
type PhaseInput struct {
	Name       string  `json:"name"`
	TargetDose float64 `json:"target_dose_lxh"`
}

// GetTrial 读取试验。
func (s *Service) GetTrial(id int64) (*model.Trial, error) { return s.trials.GetByID(id) }

// ListTrials 列出全部试验。
func (s *Service) ListTrials() ([]*model.Trial, error) { return s.trials.List() }

// Phases 返回试验的阶段列表。
func (s *Service) Phases(trialID int64) ([]*model.TrialPhase, error) {
	return s.trials.PhasesByTrial(trialID)
}

// Artwork 读取藏品。
func (s *Service) Artwork(id int64) (*model.Artwork, error) { return s.artworks.GetByID(id) }

// ListArtworks 列出全部藏品。
func (s *Service) ListArtworks() ([]*model.Artwork, error) { return s.artworks.List() }

// Coupons 列出某藏品的试片。
func (s *Service) Coupons(artworkID int64) ([]*model.Coupon, error) {
	return s.artworks.CouponsByArtwork(artworkID)
}
