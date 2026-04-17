// Package skadnetwork 处理 Apple SKAdNetwork / AdAttributionKit postback。
package skadnetwork

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/adortb/adortb-mmp/internal"
)

// postbackPayload Apple SKAN postback JSON 结构（v4.0 简化支持）。
type postbackPayload struct {
	Version              string `json:"version"`
	AdNetworkID          string `json:"ad-network-id"`
	CampaignID           int    `json:"campaign-id"`
	TransactionID        string `json:"transaction-id"`
	AttributionSignature string `json:"attribution-signature"`
	Redownload           bool   `json:"redownload"`
	SourceAppID          int64  `json:"source-app-id"`
	AppID                int64  `json:"app-id"`
	ConversionValue      int    `json:"conversion-value"`
}

// Parser 解析并存储 SKAN postback。
type Parser struct {
	db     *sql.DB
	signer *Signer
}

// NewParser 创建 SKAN 解析器。
func NewParser(db *sql.DB, signer *Signer) *Parser {
	return &Parser{db: db, signer: signer}
}

// Parse 从 HTTP body 解析 postback，验签后存档。
func (p *Parser) Parse(ctx context.Context, body io.Reader) (*internal.SKANPostback, error) {
	data, err := io.ReadAll(io.LimitReader(body, 64*1024))
	if err != nil {
		return nil, fmt.Errorf("read postback body: %w", err)
	}

	var payload postbackPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse postback json: %w", err)
	}

	if err := p.signer.Verify(&payload); err != nil {
		return nil, fmt.Errorf("signature verification: %w", err)
	}

	pb := &internal.SKANPostback{
		Version:              payload.Version,
		AdNetworkID:          payload.AdNetworkID,
		CampaignID:           payload.CampaignID,
		TransactionID:        payload.TransactionID,
		AttributionSignature: payload.AttributionSignature,
		SourceAppID:          fmt.Sprintf("%d", payload.SourceAppID),
		AppID:                fmt.Sprintf("%d", payload.AppID),
		ConversionValue:      payload.ConversionValue,
		ReceivedAt:           time.Now().UTC(),
	}

	if err := p.save(ctx, pb); err != nil {
		return nil, err
	}
	return pb, nil
}

func (p *Parser) save(ctx context.Context, pb *internal.SKANPostback) error {
	const q = `
		INSERT INTO mmp_skan_postbacks
		  (version, ad_network_id, campaign_id, transaction_id,
		   attribution_signature, source_app_id, app_id, conversion_value, received_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT DO NOTHING`

	_, err := p.db.ExecContext(ctx, q,
		pb.Version, pb.AdNetworkID, pb.CampaignID, pb.TransactionID,
		pb.AttributionSignature, pb.SourceAppID, pb.AppID,
		pb.ConversionValue, pb.ReceivedAt,
	)
	return err
}
