// Package click 处理广告点击的存储（Redis 缓存 + PostgreSQL 归档）。
package click

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/adortb/adortb-mmp/internal"
)

const (
	clickCacheTTL = 30 * time.Minute
	cachePrefix   = "mmp:click:"
)

// Store 负责点击数据的持久化与查询。
type Store struct {
	db    *sql.DB
	redis *redis.Client
}

// NewStore 创建点击存储实例。
func NewStore(db *sql.DB, rdb *redis.Client) *Store {
	return &Store{db: db, redis: rdb}
}

// Save 将点击写入 Redis 缓存（30min）并异步归档到 PG。
func (s *Store) Save(ctx context.Context, c *internal.Click) error {
	if err := s.cacheClick(ctx, c); err != nil {
		return fmt.Errorf("click cache: %w", err)
	}
	if err := s.archiveClick(ctx, c); err != nil {
		return fmt.Errorf("click archive: %w", err)
	}
	return nil
}

// FindByDeviceID 在 PG 中查找指定 deviceID 在时间窗口内最近的点击。
func (s *Store) FindByDeviceID(ctx context.Context, deviceID string, since time.Time) (*internal.Click, error) {
	const q = `
		SELECT click_id, campaign_id, creative_id, publisher_id, advertiser_id,
		       device_id, ip, user_agent, os, device_model, country,
		       click_time, deep_link, fingerprint_hash
		FROM mmp_clicks
		WHERE device_id = $1 AND click_time >= $2
		ORDER BY click_time DESC
		LIMIT 1`

	return s.scanClick(s.db.QueryRowContext(ctx, q, deviceID, since))
}

// FindByFingerprint 在 PG 中查找指定指纹在时间窗口内最近的点击。
func (s *Store) FindByFingerprint(ctx context.Context, fpHash string, since time.Time) (*internal.Click, error) {
	const q = `
		SELECT click_id, campaign_id, creative_id, publisher_id, advertiser_id,
		       device_id, ip, user_agent, os, device_model, country,
		       click_time, deep_link, fingerprint_hash
		FROM mmp_clicks
		WHERE fingerprint_hash = $1 AND click_time >= $2
		ORDER BY click_time DESC
		LIMIT 1`

	return s.scanClick(s.db.QueryRowContext(ctx, q, fpHash, since))
}

// GetCached 从 Redis 获取点击缓存（用于实时归因快速路径）。
func (s *Store) GetCached(ctx context.Context, clickID string) (*internal.Click, error) {
	data, err := s.redis.Get(ctx, cachePrefix+clickID).Bytes()
	if err != nil {
		return nil, err
	}
	var c internal.Click
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) cacheClick(ctx context.Context, c *internal.Click) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return s.redis.Set(ctx, cachePrefix+c.ClickID, data, clickCacheTTL).Err()
}

func (s *Store) archiveClick(ctx context.Context, c *internal.Click) error {
	const q = `
		INSERT INTO mmp_clicks
		  (click_id, campaign_id, creative_id, publisher_id, advertiser_id,
		   device_id, ip, user_agent, os, device_model, country,
		   click_time, deep_link, fingerprint_hash)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (click_id) DO NOTHING`

	_, err := s.db.ExecContext(ctx, q,
		c.ClickID, c.CampaignID, c.CreativeID, c.PublisherID, c.AdvertiserID,
		c.DeviceID, c.IP, c.UserAgent, c.OS, c.DeviceModel, c.Country,
		c.ClickTime, c.DeepLink, c.FingerprintHash,
	)
	return err
}

func (s *Store) scanClick(row *sql.Row) (*internal.Click, error) {
	var c internal.Click
	err := row.Scan(
		&c.ClickID, &c.CampaignID, &c.CreativeID, &c.PublisherID, &c.AdvertiserID,
		&c.DeviceID, &c.IP, &c.UserAgent, &c.OS, &c.DeviceModel, &c.Country,
		&c.ClickTime, &c.DeepLink, &c.FingerprintHash,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}
