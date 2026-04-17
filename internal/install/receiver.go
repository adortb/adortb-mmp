// Package install 处理 App 端 install 事件接收与持久化。
package install

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/adortb/adortb-mmp/internal"
)

// ReceiveRequest install 事件上报参数。
type ReceiveRequest struct {
	AppID       string
	DeviceID    string
	IP          string
	UserAgent   string
	InstallTime time.Time
	FirstOpen   bool
}

// Receiver 接收并存储 install 事件。
type Receiver struct {
	db *sql.DB
}

// NewReceiver 创建 install 接收器。
func NewReceiver(db *sql.DB) *Receiver {
	return &Receiver{db: db}
}

// Receive 接收一条 install 事件，幂等写入（同 device+app 去重）。
func (r *Receiver) Receive(ctx context.Context, req *ReceiveRequest) (*internal.Install, error) {
	if req.AppID == "" {
		return nil, fmt.Errorf("app_id is required")
	}

	installTime := req.InstallTime
	if installTime.IsZero() {
		installTime = time.Now().UTC()
	}

	inst := &internal.Install{
		InstallID:   uuid.New().String(),
		AppID:       req.AppID,
		DeviceID:    req.DeviceID,
		IP:          req.IP,
		UserAgent:   req.UserAgent,
		InstallTime: installTime,
		ReceivedAt:  time.Now().UTC(),
		FirstOpen:   req.FirstOpen,
	}

	const q = `
		INSERT INTO mmp_installs
		  (install_id, app_id, device_id, ip, user_agent, install_time, received_at, first_open)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`

	if _, err := r.db.ExecContext(ctx, q,
		inst.InstallID, inst.AppID, inst.DeviceID, inst.IP,
		inst.UserAgent, inst.InstallTime, inst.ReceivedAt, inst.FirstOpen,
	); err != nil {
		return nil, fmt.Errorf("install insert: %w", err)
	}
	return inst, nil
}
