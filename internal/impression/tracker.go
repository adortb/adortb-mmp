// Package impression 处理广告展示追踪（view-through 归因依赖）。
package impression

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/adortb/adortb-mmp/internal"
)

// TrackRequest 一次展示追踪请求。
type TrackRequest struct {
	CampaignID  int64
	CreativeID  int64
	DeviceID    string
	IP          string
	UserAgent   string
	OS          string
	DeviceModel string
}

// Tracker 记录广告展示事件。
type Tracker struct {
	db *sql.DB
}

// NewTracker 创建展示追踪器。
func NewTracker(db *sql.DB) *Tracker {
	return &Tracker{db: db}
}

// Track 记录一次展示并持久化。
func (t *Tracker) Track(ctx context.Context, req *TrackRequest) (*internal.Impression, error) {
	imp := &internal.Impression{
		ImpressionID:    uuid.New().String(),
		CampaignID:      req.CampaignID,
		CreativeID:      req.CreativeID,
		DeviceID:        req.DeviceID,
		FingerprintHash: buildFingerprintHash(req.IP, req.UserAgent, req.OS, req.DeviceModel),
		ImpressionTime:  time.Now().UTC(),
	}

	const q = `
		INSERT INTO mmp_impressions
		  (impression_id, campaign_id, creative_id, device_id, fingerprint_hash, impression_time)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (impression_id) DO NOTHING`

	if _, err := t.db.ExecContext(ctx, q,
		imp.ImpressionID, imp.CampaignID, imp.CreativeID,
		imp.DeviceID, imp.FingerprintHash, imp.ImpressionTime,
	); err != nil {
		return nil, fmt.Errorf("impression insert: %w", err)
	}
	return imp, nil
}

// FindByDeviceID 查找时间窗口内最近的展示（view-through 匹配用）。
func (t *Tracker) FindByDeviceID(ctx context.Context, deviceID string, since time.Time) (*internal.Impression, error) {
	const q = `
		SELECT impression_id, campaign_id, creative_id, device_id, fingerprint_hash, impression_time
		FROM mmp_impressions
		WHERE device_id = $1 AND impression_time >= $2
		ORDER BY impression_time DESC
		LIMIT 1`

	var imp internal.Impression
	err := t.db.QueryRowContext(ctx, q, deviceID, since).Scan(
		&imp.ImpressionID, &imp.CampaignID, &imp.CreativeID,
		&imp.DeviceID, &imp.FingerprintHash, &imp.ImpressionTime,
	)
	if err != nil {
		return nil, err
	}
	return &imp, nil
}

// FindByFingerprint 按指纹查找展示（设备 ID 不可用时的 fallback）。
func (t *Tracker) FindByFingerprint(ctx context.Context, fpHash string, since time.Time) (*internal.Impression, error) {
	const q = `
		SELECT impression_id, campaign_id, creative_id, device_id, fingerprint_hash, impression_time
		FROM mmp_impressions
		WHERE fingerprint_hash = $1 AND impression_time >= $2
		ORDER BY impression_time DESC
		LIMIT 1`

	var imp internal.Impression
	err := t.db.QueryRowContext(ctx, q, fpHash, since).Scan(
		&imp.ImpressionID, &imp.CampaignID, &imp.CreativeID,
		&imp.DeviceID, &imp.FingerprintHash, &imp.ImpressionTime,
	)
	if err != nil {
		return nil, err
	}
	return &imp, nil
}

func buildFingerprintHash(ip, ua, os, deviceModel string) string {
	host, _, err := net.SplitHostPort(ip)
	if err != nil {
		host = ip
	}
	raw := strings.Join([]string{host, ua, os, deviceModel}, "|")
	h := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", h[:16])
}
