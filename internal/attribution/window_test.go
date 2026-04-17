package attribution

import (
	"testing"
	"time"
)

func TestInClickWindow(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name        string
		clickTime   time.Time
		installTime time.Time
		want        bool
	}{
		{
			name:        "在窗口内（1小时前点击）",
			clickTime:   now.Add(-1 * time.Hour),
			installTime: now,
			want:        true,
		},
		{
			name:        "在窗口内（6天前点击）",
			clickTime:   now.Add(-6 * 24 * time.Hour),
			installTime: now,
			want:        true,
		},
		{
			name:        "恰好在窗口边界（7天）",
			clickTime:   now.Add(-ClickWindow),
			installTime: now,
			want:        true,
		},
		{
			name:        "超出窗口（8天前点击）",
			clickTime:   now.Add(-8 * 24 * time.Hour),
			installTime: now,
			want:        false,
		},
		{
			name:        "点击在安装之后（无效）",
			clickTime:   now.Add(1 * time.Hour),
			installTime: now,
			want:        false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := InClickWindow(tc.clickTime, tc.installTime)
			if got != tc.want {
				t.Errorf("InClickWindow() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInViewWindow(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name        string
		impTime     time.Time
		installTime time.Time
		want        bool
	}{
		{
			name:        "在 view 窗口内（12小时前展示）",
			impTime:     now.Add(-12 * time.Hour),
			installTime: now,
			want:        true,
		},
		{
			name:        "恰好在窗口边界（1天）",
			impTime:     now.Add(-ViewWindow),
			installTime: now,
			want:        true,
		},
		{
			name:        "超出 view 窗口（2天前展示）",
			impTime:     now.Add(-2 * 24 * time.Hour),
			installTime: now,
			want:        false,
		},
		{
			name:        "展示在安装之后（无效）",
			impTime:     now.Add(1 * time.Hour),
			installTime: now,
			want:        false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := InViewWindow(tc.impTime, tc.installTime)
			if got != tc.want {
				t.Errorf("InViewWindow() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWindowStarts(t *testing.T) {
	now := time.Date(2026, 4, 18, 12, 0, 0, 0, time.UTC)

	clickStart := ClickWindowStart(now)
	if now.Sub(clickStart) != ClickWindow {
		t.Errorf("ClickWindowStart diff = %v, want %v", now.Sub(clickStart), ClickWindow)
	}

	viewStart := ViewWindowStart(now)
	if now.Sub(viewStart) != ViewWindow {
		t.Errorf("ViewWindowStart diff = %v, want %v", now.Sub(viewStart), ViewWindow)
	}
}
