// Package attribution 实现归因决策：click > view > organic，优先 last click。
package attribution

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/adortb/adortb-mmp/internal"
	"github.com/adortb/adortb-mmp/internal/click"
	"github.com/adortb/adortb-mmp/internal/impression"
)

// Engine 执行归因决策并持久化结果。
type Engine struct {
	db            *sql.DB
	clickStore    *click.Store
	impTracker    *impression.Tracker
	log           *slog.Logger
}

// NewEngine 创建归因引擎。
func NewEngine(db *sql.DB, cs *click.Store, it *impression.Tracker, log *slog.Logger) *Engine {
	return &Engine{db: db, clickStore: cs, impTracker: it, log: log}
}

// Attribute 对一次安装执行归因决策，优先级：
//  1. 精确设备 ID 匹配（IDFA/GAID）+ 7 天 click 窗口
//  2. 指纹匹配（ip+ua+os+model）+ 24h click 窗口（置信度低）
//  3. view-through：1 天 impression 窗口
//  4. organic
func (e *Engine) Attribute(ctx context.Context, install *internal.Install) (*internal.Attribution, error) {
	now := install.InstallTime
	if now.IsZero() {
		now = time.Now().UTC()
	}

	attr := &internal.Attribution{
		InstallID:       install.InstallID,
		AttributionType: internal.AttributionTypeOrganic,
		AttributedAt:    time.Now().UTC(),
	}

	// Step 1: 设备 ID 精确匹配
	if install.DeviceID != "" {
		c, err := e.clickStore.FindByDeviceID(ctx, install.DeviceID, ClickWindowStart(now))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("device click lookup: %w", err)
		}
		if c != nil && InClickWindow(c.ClickTime, now) {
			attr.ClickID = c.ClickID
			attr.CampaignID = c.CampaignID
			attr.AttributionType = internal.AttributionTypeClick
			e.log.InfoContext(ctx, "attributed by device_id",
				slog.String("install_id", install.InstallID),
				slog.String("click_id", c.ClickID),
			)
			return e.save(ctx, attr)
		}
	}

	// Step 2: 指纹匹配（24h 窗口，置信度较低）
	if install.IP != "" && install.UserAgent != "" {
		fpHash := buildFingerprintHash(install.IP, install.UserAgent)
		c, err := e.clickStore.FindByFingerprint(ctx, fpHash, ViewWindowStart(now))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("fingerprint click lookup: %w", err)
		}
		if c != nil && InClickWindow(c.ClickTime, now) {
			attr.ClickID = c.ClickID
			attr.CampaignID = c.CampaignID
			attr.AttributionType = internal.AttributionTypeClick
			e.log.InfoContext(ctx, "attributed by fingerprint",
				slog.String("install_id", install.InstallID),
				slog.String("click_id", c.ClickID),
			)
			return e.save(ctx, attr)
		}
	}

	// Step 3: view-through（仅在 click 匹配失败后才使用）
	if install.DeviceID != "" {
		imp, err := e.impTracker.FindByDeviceID(ctx, install.DeviceID, ViewWindowStart(now))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("view-through lookup: %w", err)
		}
		if imp != nil && InViewWindow(imp.ImpressionTime, now) {
			attr.ImpressionID = imp.ImpressionID
			attr.CampaignID = imp.CampaignID
			attr.AttributionType = internal.AttributionTypeView
			e.log.InfoContext(ctx, "attributed by view-through",
				slog.String("install_id", install.InstallID),
				slog.String("impression_id", imp.ImpressionID),
			)
			return e.save(ctx, attr)
		}
	}

	// Step 4: organic
	e.log.InfoContext(ctx, "organic install", slog.String("install_id", install.InstallID))
	return e.save(ctx, attr)
}

// save 将归因结果写入数据库。
func (e *Engine) save(ctx context.Context, attr *internal.Attribution) (*internal.Attribution, error) {
	const q = `
		INSERT INTO mmp_attributions
		  (install_id, click_id, impression_id, attribution_type, campaign_id, attributed_at)
		VALUES ($1, NULLIF($2,''), NULLIF($3,''), $4, NULLIF($5,0), $6)
		RETURNING id`

	var id int64
	err := e.db.QueryRowContext(ctx, q,
		attr.InstallID, attr.ClickID, attr.ImpressionID,
		attr.AttributionType, attr.CampaignID, attr.AttributedAt,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("attribution save: %w", err)
	}
	attr.ID = id
	return attr, nil
}

// GetByInstall 查询安装的归因结果。
func (e *Engine) GetByInstall(ctx context.Context, installID string) (*internal.Attribution, error) {
	const q = `
		SELECT id, install_id, COALESCE(click_id,''), COALESCE(impression_id,''),
		       attribution_type, COALESCE(campaign_id,0), attributed_at
		FROM mmp_attributions
		WHERE install_id = $1
		ORDER BY id DESC
		LIMIT 1`

	var attr internal.Attribution
	var attrType string
	err := e.db.QueryRowContext(ctx, q, installID).Scan(
		&attr.ID, &attr.InstallID, &attr.ClickID, &attr.ImpressionID,
		&attrType, &attr.CampaignID, &attr.AttributedAt,
	)
	if err != nil {
		return nil, err
	}
	attr.AttributionType = internal.AttributionType(attrType)
	return &attr, nil
}

// buildFingerprintHash 简化版：仅用 ip+ua 构建指纹，与 install 上报字段对齐。
func buildFingerprintHash(ip, ua string) string {
	// 复用 click 包的逻辑，通过传入已归一化的字段
	return click.BuildFingerprintHash(ip, ua, "", "")
}
