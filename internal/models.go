// Package internal 定义 MMP 服务共享数据结构。
package internal

import "time"

// Click 表示一次广告点击记录。
type Click struct {
	ClickID         string
	CampaignID      int64
	CreativeID      int64
	PublisherID     int64
	AdvertiserID    int64
	DeviceID        string // IDFA/GAID（已哈希）
	IP              string
	UserAgent       string
	OS              string
	DeviceModel     string
	Country         string
	ClickTime       time.Time
	DeepLink        string
	FingerprintHash string
}

// Impression 表示一次广告展示记录。
type Impression struct {
	ImpressionID    string
	CampaignID      int64
	CreativeID      int64
	DeviceID        string
	FingerprintHash string
	ImpressionTime  time.Time
}

// Install 表示 App 端上报的安装事件。
type Install struct {
	InstallID   string
	AppID       string
	DeviceID    string
	IP          string
	UserAgent   string
	InstallTime time.Time
	ReceivedAt  time.Time
	FirstOpen   bool
}

// AttributionType 归因类型。
type AttributionType string

const (
	AttributionTypeClick   AttributionType = "click"
	AttributionTypeView    AttributionType = "view"
	AttributionTypeOrganic AttributionType = "organic"
)

// Attribution 表示一次归因结果。
type Attribution struct {
	ID              int64
	InstallID       string
	ClickID         string
	ImpressionID    string
	AttributionType AttributionType
	CampaignID      int64
	AttributedAt    time.Time
}

// PostbackConfig 广告主回调配置。
type PostbackConfig struct {
	ID           int64
	AdvertiserID int64
	Event        string
	URL          string
	Method       string
	Template     string
}

// SKANPostback Apple SKAdNetwork 回调数据。
type SKANPostback struct {
	ID                   int64
	Version              string
	AdNetworkID          string
	CampaignID           int
	TransactionID        string
	AttributionSignature string
	SourceAppID          string
	AppID                string
	ConversionValue      int
	ReceivedAt           time.Time
}
