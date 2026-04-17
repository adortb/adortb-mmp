// Package click 处理广告点击追踪。
package click

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/adortb/adortb-mmp/internal"
)

// Tracker 接收广告点击，生成唯一 click_id，写入存储。
type Tracker struct {
	store *Store
}

// NewTracker 创建点击追踪器。
func NewTracker(store *Store) *Tracker {
	return &Tracker{store: store}
}

// TrackRequest 包含一次点击的请求参数。
type TrackRequest struct {
	CampaignID   int64
	CreativeID   int64
	PublisherID  int64
	AdvertiserID int64
	DeviceID     string
	IP           string
	UserAgent    string
	OS           string
	DeviceModel  string
	Country      string
	DeepLink     string
}

// Track 记录一次广告点击，返回 click_id 和归一化点击对象。
func (t *Tracker) Track(ctx context.Context, req *TrackRequest) (*internal.Click, error) {
	click := &internal.Click{
		ClickID:         uuid.New().String(),
		CampaignID:      req.CampaignID,
		CreativeID:      req.CreativeID,
		PublisherID:     req.PublisherID,
		AdvertiserID:    req.AdvertiserID,
		DeviceID:        req.DeviceID,
		IP:              normalizeIP(req.IP),
		UserAgent:       req.UserAgent,
		OS:              req.OS,
		DeviceModel:     req.DeviceModel,
		Country:         req.Country,
		ClickTime:       time.Now().UTC(),
		DeepLink:        req.DeepLink,
		FingerprintHash: BuildFingerprintHash(req.IP, req.UserAgent, req.OS, req.DeviceModel),
	}

	if err := t.store.Save(ctx, click); err != nil {
		return nil, fmt.Errorf("track click: %w", err)
	}
	return click, nil
}

// BuildFingerprintHash 用 ip+ua+os+device_model 生成指纹哈希。
// 用于 iOS 设备 ID 不可用时的模糊匹配，置信度较低。
func BuildFingerprintHash(ip, ua, os, deviceModel string) string {
	normalized := normalizeIP(ip)
	raw := strings.Join([]string{normalized, ua, os, deviceModel}, "|")
	h := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", h[:16]) // 128 位足够区分
}

// normalizeIP 去掉端口，保留纯 IP 地址。
func normalizeIP(raw string) string {
	host, _, err := net.SplitHostPort(raw)
	if err != nil {
		return raw
	}
	return host
}
