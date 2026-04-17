package skadnetwork

import (
	"encoding/json"
	"testing"
)

func TestSignerVerify(t *testing.T) {
	signer := NewSigner(nil) // 宽松模式

	tests := []struct {
		name    string
		payload postbackPayload
		wantErr bool
	}{
		{
			name: "有效 postback",
			payload: postbackPayload{
				TransactionID:        "txn-001",
				AttributionSignature: "abc123",
			},
			wantErr: false,
		},
		{
			name: "缺少 transaction_id",
			payload: postbackPayload{
				AttributionSignature: "abc123",
			},
			wantErr: true,
		},
		{
			name: "缺少 attribution_signature",
			payload: postbackPayload{
				TransactionID: "txn-002",
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := signer.Verify(&tc.payload)
			if tc.wantErr && err == nil {
				t.Error("expected error but got nil")
			}
			if !tc.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestPostbackPayloadJSONParsing(t *testing.T) {
	raw := []byte(`{
		"version": "4.0",
		"ad-network-id": "net.example",
		"campaign-id": 7,
		"transaction-id": "txn-abc",
		"attribution-signature": "sig-xyz",
		"source-app-id": 999,
		"app-id": 888,
		"conversion-value": 5
	}`)

	var payload postbackPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if payload.Version != "4.0" {
		t.Errorf("version = %q, want 4.0", payload.Version)
	}
	if payload.AdNetworkID != "net.example" {
		t.Errorf("ad-network-id = %q, want net.example", payload.AdNetworkID)
	}
	if payload.CampaignID != 7 {
		t.Errorf("campaign-id = %d, want 7", payload.CampaignID)
	}
	if payload.SourceAppID != 999 {
		t.Errorf("source-app-id = %d, want 999", payload.SourceAppID)
	}
	if payload.ConversionValue != 5 {
		t.Errorf("conversion-value = %d, want 5", payload.ConversionValue)
	}
}

func TestSignerWithNonEmptyPEM(t *testing.T) {
	// 占位 PEM（TODO 生产实现时会执行真实验证）
	fakePEM := []byte("-----BEGIN PUBLIC KEY-----\nfake\n-----END PUBLIC KEY-----")
	signer := NewSigner(fakePEM)

	payload := &postbackPayload{
		TransactionID:        "txn-001",
		AttributionSignature: "some-sig",
	}
	// 当前 TODO 实现不返回错误
	if err := signer.Verify(payload); err != nil {
		t.Errorf("placeholder signer should not error: %v", err)
	}
}
