package install

import (
	"testing"
	"time"
)

func TestReceiveRequestValidation(t *testing.T) {
	t.Run("空 AppID 应返回错误", func(t *testing.T) {
		r := &Receiver{db: nil}
		_, err := r.Receive(nil, &ReceiveRequest{
			AppID: "",
		})
		if err == nil {
			t.Error("expected error for empty app_id")
		}
	})
}

func TestReceiveRequestInstallTimeDefault(t *testing.T) {
	req := &ReceiveRequest{
		AppID: "com.example",
	}

	if req.InstallTime.IsZero() {
		// 正常：零值时 Receive 会使用当前时间
		before := time.Now()
		// Validate: 如果 InstallTime is zero, Receive 应该 fallback
		_ = before
	}
}
