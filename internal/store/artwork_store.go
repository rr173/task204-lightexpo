package store

import (
	"database/sql"
	"fmt"
	"time"

	"task204-lightexpo/internal/model"
)

// ArtworkStore 管理藏品的持久化。
type ArtworkStore struct{ db *sql.DB }

// NewArtworkStore 构造藏品存储。
func NewArtworkStore(db *sql.DB) *ArtworkStore { return &ArtworkStore{db: db} }

// Create 插入一条藏品记录。
func (a *ArtworkStore) Create(art *model.Artwork) (int64, error) {
	res, err := a.db.Exec(
		`INSERT INTO artworks(name, accession_no, category, material, annual_dose_limit, status, created_at)
		 VALUES(?,?,?,?,?,?,?)`,
		art.Name, art.AccessionNo, art.Category, art.Material,
		art.AnnualDoseLimit, art.Status, art.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return 0, fmt.Errorf("insert artwork: %w", err)
	}
	return res.LastInsertId()
}

// GetByID 按主键读取藏品。
func (a *ArtworkStore) GetByID(id int64) (*model.Artwork, error) {
	row := a.db.QueryRow(`SELECT id,name,accession_no,category,material,annual_dose_limit,status,created_at
		FROM artworks WHERE id=?`, id)
	return scanArtwork(row)
}

// List 返回全部藏品。
func (a *ArtworkStore) List() ([]*model.Artwork, error) {
	rows, err := a.db.Query(`SELECT id,name,accession_no,category,material,annual_dose_limit,status,created_at
		FROM artworks ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Artwork
	for rows.Next() {
		art, err := scanArtwork(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, art)
	}
	return out, rows.Err()
}

// CouponsByArtwork 返回某藏品的全部试片。
func (a *ArtworkStore) CouponsByArtwork(artworkID int64) ([]*model.Coupon, error) {
	rows, err := a.db.Query(`SELECT id,artwork_id,name,location,exposure_limit,created_at
		FROM coupons WHERE artwork_id=? ORDER BY id`, artworkID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Coupon
	for rows.Next() {
		var c model.Coupon
		var created string
		if err := rows.Scan(&c.ID, &c.ArtworkID, &c.Name, &c.Location, &c.ExposureLimit, &created); err != nil {
			return nil, err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, &c)
	}
	return out, rows.Err()
}

// CouponExists 判断试片是否存在。
func (a *ArtworkStore) CouponExists(id int64) (bool, error) {
	var n int
	err := a.db.QueryRow(`SELECT COUNT(1) FROM coupons WHERE id=?`, id).Scan(&n)
	return n > 0, err
}

// InsertCoupon 插入试片并返回主键。
func (a *ArtworkStore) InsertCoupon(c *model.Coupon) (int64, error) {
	res, err := a.db.Exec(
		`INSERT INTO coupons(artwork_id,name,location,exposure_limit,created_at) VALUES(?,?,?,?,?)`,
		c.ArtworkID, c.Name, c.Location, c.ExposureLimit, c.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return 0, fmt.Errorf("insert coupon: %w", err)
	}
	return res.LastInsertId()
}

// GetCoupon 按主键读取试片。
func (a *ArtworkStore) GetCoupon(id int64) (*model.Coupon, error) {
	row := a.db.QueryRow(`SELECT id,artwork_id,name,location,exposure_limit,created_at
		FROM coupons WHERE id=?`, id)
	var c model.Coupon
	var created string
	if err := row.Scan(&c.ID, &c.ArtworkID, &c.Name, &c.Location, &c.ExposureLimit, &created); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return &c, nil
}

type scanner interface{ Scan(dest ...any) error }

func scanArtwork(row scanner) (*model.Artwork, error) {
	var a model.Artwork
	var created string
	if err := row.Scan(&a.ID, &a.Name, &a.AccessionNo, &a.Category, &a.Material,
		&a.AnnualDoseLimit, &a.Status, &created); err != nil {
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return &a, nil
}
