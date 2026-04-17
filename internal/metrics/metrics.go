// Package metrics 提供 MMP 服务 Prometheus 指标。
package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics 持有所有 Prometheus 计数器和直方图。
type Metrics struct {
	registry *prometheus.Registry

	ClicksTotal       *prometheus.CounterVec
	ImpressionsTotal  *prometheus.CounterVec
	InstallsTotal     *prometheus.CounterVec
	AttributionsTotal *prometheus.CounterVec
	PostbacksTotal    *prometheus.CounterVec
	SKANPostbacksTotal prometheus.Counter
	AttributionDuration *prometheus.HistogramVec
}

// New 创建并注册所有指标。
func New() *Metrics {
	reg := prometheus.NewRegistry()
	m := &Metrics{registry: reg}

	m.ClicksTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "mmp_clicks_total", Help: "广告点击总数"},
		[]string{"campaign_id"},
	)
	m.ImpressionsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "mmp_impressions_total", Help: "广告展示总数"},
		[]string{"campaign_id"},
	)
	m.InstallsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "mmp_installs_total", Help: "安装事件总数"},
		[]string{"app_id"},
	)
	m.AttributionsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "mmp_attributions_total", Help: "归因结果总数"},
		[]string{"type"},
	)
	m.PostbacksTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "mmp_postbacks_total", Help: "回调发送总数"},
		[]string{"status"},
	)
	m.SKANPostbacksTotal = prometheus.NewCounter(
		prometheus.CounterOpts{Name: "mmp_skan_postbacks_total", Help: "SKAN postback 接收总数"},
	)
	m.AttributionDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "mmp_attribution_duration_seconds",
			Help:    "归因决策耗时",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"type"},
	)

	reg.MustRegister(
		m.ClicksTotal,
		m.ImpressionsTotal,
		m.InstallsTotal,
		m.AttributionsTotal,
		m.PostbacksTotal,
		m.SKANPostbacksTotal,
		m.AttributionDuration,
	)
	return m
}

// Handler 返回 Prometheus HTTP handler。
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Registry 暴露内部注册表，供中间件使用。
func (m *Metrics) Registry() *prometheus.Registry {
	return m.registry
}
