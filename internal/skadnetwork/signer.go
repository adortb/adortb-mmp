// Package skadnetwork 提供 Apple SKAN 签名验证逻辑。
package skadnetwork

import "fmt"

// Signer 负责验证 Apple SKAN postback 签名。
// 生产环境需下载 Apple 公钥并使用 ECDSA 验证 attribution-signature。
type Signer struct {
	// publicKeyPEM 是 Apple SKAN 公钥的 PEM 编码（占位，待生产注入）
	publicKeyPEM []byte
}

// NewSigner 创建签名验证器。publicKeyPEM 为空时降级到宽松模式（仅记录）。
func NewSigner(publicKeyPEM []byte) *Signer {
	return &Signer{publicKeyPEM: publicKeyPEM}
}

// postbackPayload 在 signer 包内复用（通过接口）— 这里定义可验证的最小字段集。
type verifiable interface {
	getSignature() string
	getAdNetworkID() string
	getTransactionID() string
}

// Verify 验证 postback 签名。
// TODO(production): 实现 ECDSA P-256 签名验证，使用 Apple 发布的公钥。
// 参考：https://developer.apple.com/documentation/storekit/skadnetwork/verifying_an_install-validation_postback
func (s *Signer) Verify(p *postbackPayload) error {
	if p.TransactionID == "" {
		return fmt.Errorf("missing transaction_id")
	}
	if p.AttributionSignature == "" {
		return fmt.Errorf("missing attribution_signature")
	}

	// 公钥为空时使用宽松模式（开发/测试环境）
	if len(s.publicKeyPEM) == 0 {
		return nil
	}

	// TODO: 实现真实 ECDSA 验证逻辑
	// message := buildSKANMessage(p)
	// return ecdsaVerify(s.publicKeyPEM, message, p.AttributionSignature)
	return nil
}
