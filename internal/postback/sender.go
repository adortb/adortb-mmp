// Package postback 向广告主发送归因回调（支持宏替换）。
package postback

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/adortb/adortb-mmp/internal"
)

// Sender 向广告主配置的 URL 发送归因事件回调。
type Sender struct {
	db         *sql.DB
	httpClient *http.Client
	log        *slog.Logger
}

// NewSender 创建回调发送器。
func NewSender(db *sql.DB, log *slog.Logger) *Sender {
	return &Sender{
		db: db,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		log: log,
	}
}

// SendInstallPostback 查找广告主的 install 回调配置并发送。
func (s *Sender) SendInstallPostback(ctx context.Context, attr *internal.Attribution, install *internal.Install) {
	configs, err := s.loadConfigs(ctx, attr.CampaignID, "install")
	if err != nil {
		s.log.WarnContext(ctx, "load postback configs failed",
			slog.String("install_id", install.InstallID),
			slog.String("error", err.Error()),
		)
		return
	}

	for _, cfg := range configs {
		go s.send(context.WithoutCancel(ctx), cfg, attr, install)
	}
}

func (s *Sender) send(ctx context.Context, cfg internal.PostbackConfig, attr *internal.Attribution, install *internal.Install) {
	url := replaceMacros(cfg.URL, attr, install)

	var bodyReader io.Reader
	method := strings.ToUpper(cfg.Method)
	if method == "POST" && cfg.Template != "" {
		body := replaceMacros(cfg.Template, attr, install)
		bodyReader = strings.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		s.log.WarnContext(ctx, "postback build request failed",
			slog.Int64("config_id", cfg.ID),
			slog.String("error", err.Error()),
		)
		return
	}
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		s.log.WarnContext(ctx, "postback send failed",
			slog.Int64("config_id", cfg.ID),
			slog.String("url", url),
			slog.String("error", err.Error()),
		)
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	s.log.InfoContext(ctx, "postback sent",
		slog.Int64("config_id", cfg.ID),
		slog.Int("status", resp.StatusCode),
	)
}

// replaceMacros 替换 URL/template 中的广告宏（AppsFlyer/Adjust 风格）。
func replaceMacros(template string, attr *internal.Attribution, install *internal.Install) string {
	var clickTime string
	if !install.InstallTime.IsZero() {
		clickTime = install.InstallTime.Format(time.RFC3339)
	}

	pairs := []string{
		"{device_id}", install.DeviceID,
		"{campaign_id}", fmt.Sprintf("%d", attr.CampaignID),
		"{click_id}", attr.ClickID,
		"{install_id}", attr.InstallID,
		"{click_time}", clickTime,
		"{install_time}", install.InstallTime.Format(time.RFC3339),
		"{attribution_type}", string(attr.AttributionType),
		"{app_id}", install.AppID,
	}
	return strings.NewReplacer(pairs...).Replace(template)
}

// loadConfigs 从数据库查询广告主的回调配置。
func (s *Sender) loadConfigs(ctx context.Context, campaignID int64, event string) ([]internal.PostbackConfig, error) {
	// campaignID 对应 advertiser，实际生产需要通过 campaign → advertiser 查询
	// 这里简化：直接按 campaign_id 作为 advertiser_id 查询
	const q = `
		SELECT id, advertiser_id, event, url, method, COALESCE(template,'')
		FROM mmp_postback_configs
		WHERE advertiser_id = $1 AND event = $2`

	rows, err := s.db.QueryContext(ctx, q, campaignID, event)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var configs []internal.PostbackConfig
	for rows.Next() {
		var cfg internal.PostbackConfig
		if err := rows.Scan(&cfg.ID, &cfg.AdvertiserID, &cfg.Event,
			&cfg.URL, &cfg.Method, &cfg.Template); err != nil {
			return nil, err
		}
		configs = append(configs, cfg)
	}
	return configs, rows.Err()
}

// UpsertConfig 新增或更新广告主 postback 配置。
func (s *Sender) UpsertConfig(ctx context.Context, cfg *internal.PostbackConfig) error {
	var buf bytes.Buffer
	buf.WriteString("INSERT INTO mmp_postback_configs")
	buf.WriteString("  (advertiser_id, event, url, method, template)")
	buf.WriteString(" VALUES ($1,$2,$3,$4,$5)")
	buf.WriteString(" ON CONFLICT (advertiser_id, event) DO UPDATE")
	buf.WriteString("   SET url=$3, method=$4, template=$5")

	_, err := s.db.ExecContext(ctx, buf.String(),
		cfg.AdvertiserID, cfg.Event, cfg.URL, cfg.Method, cfg.Template,
	)
	return err
}
