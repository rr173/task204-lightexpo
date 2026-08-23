// Package model 定义博物馆藏品光照暴露试验台的领域实体与错误。
package model

import "time"

// Artwork 表示一件被登记进光照暴露试验台的博物馆藏品。
//
// AnnualDoseLimit 是藏品允许的年度累积光照剂量（单位：lx·h），
// 当某试验累计剂量越过该阈值时，试验必须进入超限（over_limit）状态，
// 只允许记录复核，不允许继续曝光。
type Artwork struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	AccessionNo     string    `json:"accession_no"`
	Category        string    `json:"category"`
	Material        string    `json:"material"`
	AnnualDoseLimit float64   `json:"annual_dose_limit_lxh"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
}

// ArtworkStatus 常量。
const (
	ArtworkStatusActive   = "active"
	ArtworkStatusInactive = "inactive"
)

// Coupon 表示藏品上某一位点（如画面局部、纺织品样块）的试验试片。
// ExposureLimit 为该试片允许的暴露剂量，默认继承藏品年度限值。
type Coupon struct {
	ID            int64     `json:"id"`
	ArtworkID     int64     `json:"artwork_id"`
	Name          string    `json:"name"`
	Location      string    `json:"location"`
	ExposureLimit float64   `json:"exposure_limit_lxh"`
	CreatedAt     time.Time `json:"created_at"`
}

// LightSource 表示一个光照试验中可被启用的光源配置。
//
// 状态机：draft（草稿）→ active（生效）→ disabled（停用）。
// 只有 active 的光源才能被采样批引用。
type LightSource struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	SourceType    string    `json:"source_type"`
	ColorTempK    int       `json:"color_temp_k"`
	DefaultWeight float64   `json:"default_spectral_weight"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// LightSourceStatus 常量。
const (
	LightSourceDraft    = "draft"
	LightSourceActive   = "active"
	LightSourceDisabled = "disabled"
)
