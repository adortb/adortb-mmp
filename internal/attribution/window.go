// Package attribution 实现归因决策引擎。
package attribution

import "time"

// 行业标准归因窗口。
const (
	ClickWindow = 7 * 24 * time.Hour // click 7 天
	ViewWindow  = 24 * time.Hour     // view-through 1 天
)

// ClickWindowStart 返回 click 归因窗口起始时间。
func ClickWindowStart(now time.Time) time.Time {
	return now.Add(-ClickWindow)
}

// ViewWindowStart 返回 view-through 归因窗口起始时间。
func ViewWindowStart(now time.Time) time.Time {
	return now.Add(-ViewWindow)
}

// InClickWindow 判断点击时间是否在 click 归因窗口内。
func InClickWindow(clickTime, installTime time.Time) bool {
	return installTime.Sub(clickTime) <= ClickWindow && clickTime.Before(installTime)
}

// InViewWindow 判断展示时间是否在 view-through 归因窗口内。
func InViewWindow(impTime, installTime time.Time) bool {
	return installTime.Sub(impTime) <= ViewWindow && impTime.Before(installTime)
}
