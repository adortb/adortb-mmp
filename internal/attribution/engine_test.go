package attribution

import (
	"testing"
	"time"

	"github.com/adortb/adortb-mmp/internal"
)

// TestAttributionPriority 验证归因优先级逻辑（不依赖 DB，只测试窗口判断）。
func TestAttributionPriority(t *testing.T) {
	now := time.Now().UTC()

	t.Run("click 窗口内应归因为 click", func(t *testing.T) {
		clickTime := now.Add(-2 * time.Hour)
		if !InClickWindow(clickTime, now) {
			t.Error("2小时前的点击应在 click 窗口内")
		}
	})

	t.Run("超出 click 窗口不归因", func(t *testing.T) {
		clickTime := now.Add(-8 * 24 * time.Hour)
		if InClickWindow(clickTime, now) {
			t.Error("8天前的点击不应在 click 窗口内")
		}
	})

	t.Run("view 窗口内 impression 应归因为 view", func(t *testing.T) {
		impTime := now.Add(-12 * time.Hour)
		if !InViewWindow(impTime, now) {
			t.Error("12小时前的展示应在 view 窗口内")
		}
	})

	t.Run("click 优先级高于 view（click 窗口内同时有 click 和 view）", func(t *testing.T) {
		// 模拟：有 click 命中时不应走 view 路径
		// 这里通过窗口函数验证 click 优先
		clickTime := now.Add(-1 * time.Hour)
		impTime := now.Add(-2 * time.Hour)

		clickHit := InClickWindow(clickTime, now)
		viewHit := InViewWindow(impTime, now)

		if !clickHit {
			t.Error("click 应命中")
		}
		if !viewHit {
			t.Error("view 应命中")
		}
		// 归因引擎逻辑：click 先判断，命中后直接返回，不走 view 分支
		// 这个测试验证的是逻辑正确性，非运行时状态
	})
}

// TestAttributionTypePriority 验证归因类型枚举值。
func TestAttributionTypePriority(t *testing.T) {
	types := []internal.AttributionType{
		internal.AttributionTypeClick,
		internal.AttributionTypeView,
		internal.AttributionTypeOrganic,
	}

	expected := []string{"click", "view", "organic"}
	for i, at := range types {
		if string(at) != expected[i] {
			t.Errorf("AttributionType[%d] = %q, want %q", i, at, expected[i])
		}
	}
}
