// Package api 提供 MMP 服务的 HTTP 处理器。
package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/adortb/adortb-mmp/internal"
	"github.com/adortb/adortb-mmp/internal/attribution"
	"github.com/adortb/adortb-mmp/internal/click"
	"github.com/adortb/adortb-mmp/internal/impression"
	"github.com/adortb/adortb-mmp/internal/install"
	"github.com/adortb/adortb-mmp/internal/metrics"
	"github.com/adortb/adortb-mmp/internal/postback"
	"github.com/adortb/adortb-mmp/internal/skadnetwork"
)

// Handler 汇聚所有 MMP HTTP 处理逻辑。
type Handler struct {
	log        *slog.Logger
	metrics    *metrics.Metrics
	clicks     *click.Tracker
	imps       *impression.Tracker
	installs   *install.Receiver
	attribution *attribution.Engine
	postback   *postback.Sender
	skan       *skadnetwork.Parser
}

// New 创建 API Handler。
func New(
	log *slog.Logger,
	m *metrics.Metrics,
	ct *click.Tracker,
	it *impression.Tracker,
	ir *install.Receiver,
	ae *attribution.Engine,
	pb *postback.Sender,
	skan *skadnetwork.Parser,
) *Handler {
	return &Handler{
		log:         log,
		metrics:     m,
		clicks:      ct,
		imps:        it,
		installs:    ir,
		attribution: ae,
		postback:    pb,
		skan:        skan,
	}
}

// RegisterRoutes 将所有路由注册到 mux。
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/click", h.handleClick)
	mux.HandleFunc("POST /v1/impression", h.handleImpression)
	mux.HandleFunc("POST /v1/install", h.handleInstall)
	mux.HandleFunc("POST /v1/event", h.handleEvent)
	mux.HandleFunc("POST /v1/skan/postback", h.handleSKANPostback)
	mux.HandleFunc("GET /v1/attribution/{device_id}", h.handleGetAttribution)
	mux.HandleFunc("POST /v1/config/postback", h.handleUpsertPostbackConfig)
	mux.HandleFunc("GET /health", h.handleHealth)
}

// handleClick 处理广告点击（302 重定向到 deep_link）。
func (h *Handler) handleClick(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	campaignID, _ := strconv.ParseInt(q.Get("campaign_id"), 10, 64)
	creativeID, _ := strconv.ParseInt(q.Get("creative_id"), 10, 64)
	publisherID, _ := strconv.ParseInt(q.Get("publisher_id"), 10, 64)
	advertiserID, _ := strconv.ParseInt(q.Get("advertiser_id"), 10, 64)

	req := &click.TrackRequest{
		CampaignID:   campaignID,
		CreativeID:   creativeID,
		PublisherID:  publisherID,
		AdvertiserID: advertiserID,
		DeviceID:     q.Get("device_id"),
		IP:           clientIP(r),
		UserAgent:    r.UserAgent(),
		OS:           q.Get("os"),
		DeviceModel:  q.Get("device_model"),
		Country:      q.Get("country"),
		DeepLink:     q.Get("deep_link"),
	}

	c, err := h.clicks.Track(r.Context(), req)
	if err != nil {
		h.log.ErrorContext(r.Context(), "click track failed", slog.String("error", err.Error()))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	h.metrics.ClicksTotal.WithLabelValues(strconv.FormatInt(campaignID, 10)).Inc()

	redirectURL := req.DeepLink
	if redirectURL == "" {
		redirectURL = fmt.Sprintf("/?click_id=%s", c.ClickID)
	}
	http.Redirect(w, r, redirectURL, http.StatusFound)
}

// handleImpression 处理广告展示上报。
func (h *Handler) handleImpression(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CampaignID  int64  `json:"campaign_id"`
		CreativeID  int64  `json:"creative_id"`
		DeviceID    string `json:"device_id"`
		OS          string `json:"os"`
		DeviceModel string `json:"device_model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	trackReq := &impression.TrackRequest{
		CampaignID:  req.CampaignID,
		CreativeID:  req.CreativeID,
		DeviceID:    req.DeviceID,
		IP:          clientIP(r),
		UserAgent:   r.UserAgent(),
		OS:          req.OS,
		DeviceModel: req.DeviceModel,
	}

	imp, err := h.imps.Track(r.Context(), trackReq)
	if err != nil {
		h.log.ErrorContext(r.Context(), "impression track failed", slog.String("error", err.Error()))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	h.metrics.ImpressionsTotal.WithLabelValues(strconv.FormatInt(req.CampaignID, 10)).Inc()
	writeJSON(w, http.StatusOK, map[string]string{"impression_id": imp.ImpressionID})
}

// handleInstall 接收 App SDK 上报的 install 事件并执行归因。
func (h *Handler) handleInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AppID       string    `json:"app_id"`
		DeviceID    string    `json:"device_id"`
		InstallTime time.Time `json:"install_time"`
		FirstOpen   bool      `json:"first_open"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	inst, err := h.installs.Receive(r.Context(), &install.ReceiveRequest{
		AppID:       req.AppID,
		DeviceID:    req.DeviceID,
		IP:          clientIP(r),
		UserAgent:   r.UserAgent(),
		InstallTime: req.InstallTime,
		FirstOpen:   req.FirstOpen,
	})
	if err != nil {
		h.log.ErrorContext(r.Context(), "install receive failed", slog.String("error", err.Error()))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	h.metrics.InstallsTotal.WithLabelValues(req.AppID).Inc()

	// 归因决策（同步，通常 <5ms）
	start := time.Now()
	attr, err := h.attribution.Attribute(r.Context(), inst)
	elapsed := time.Since(start)

	if err != nil {
		h.log.ErrorContext(r.Context(), "attribution failed", slog.String("error", err.Error()))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	h.metrics.AttributionsTotal.WithLabelValues(string(attr.AttributionType)).Inc()
	h.metrics.AttributionDuration.WithLabelValues(string(attr.AttributionType)).Observe(elapsed.Seconds())

	// 异步发送 postback 回调（不阻塞响应）
	go h.postback.SendInstallPostback(r.Context(), attr, inst)

	writeJSON(w, http.StatusOK, map[string]any{
		"install_id":       inst.InstallID,
		"attribution_type": attr.AttributionType,
		"campaign_id":      attr.CampaignID,
		"click_id":         attr.ClickID,
	})
}

// handleEvent 处理 post-install 事件（open/purchase/register 等）。
func (h *Handler) handleEvent(w http.ResponseWriter, r *http.Request) {
	// 简化：记录日志，实际生产需触发对应的 postback 配置
	var req struct {
		InstallID string `json:"install_id"`
		Event     string `json:"event"`
		DeviceID  string `json:"device_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	h.log.InfoContext(r.Context(), "post-install event",
		slog.String("install_id", req.InstallID),
		slog.String("event", req.Event),
	)
	w.WriteHeader(http.StatusNoContent)
}

// handleSKANPostback 接收 Apple SKAdNetwork postback。
func (h *Handler) handleSKANPostback(w http.ResponseWriter, r *http.Request) {
	pb, err := h.skan.Parse(r.Context(), r.Body)
	if err != nil {
		h.log.WarnContext(r.Context(), "skan postback parse failed", slog.String("error", err.Error()))
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	h.metrics.SKANPostbacksTotal.Inc()
	writeJSON(w, http.StatusOK, map[string]string{"transaction_id": pb.TransactionID})
}

// handleGetAttribution 按 device_id 查询归因结果。
func (h *Handler) handleGetAttribution(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("device_id")
	if deviceID == "" {
		http.Error(w, "device_id required", http.StatusBadRequest)
		return
	}

	attr, err := h.attribution.GetByInstall(r.Context(), deviceID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, attr)
}

// handleUpsertPostbackConfig 新增/更新广告主 postback 配置。
func (h *Handler) handleUpsertPostbackConfig(w http.ResponseWriter, r *http.Request) {
	var cfg internal.PostbackConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if cfg.AdvertiserID == 0 || cfg.Event == "" || cfg.URL == "" {
		http.Error(w, "advertiser_id, event, url are required", http.StatusBadRequest)
		return
	}
	if cfg.Method == "" {
		cfg.Method = "GET"
	}
	if err := h.postback.UpsertConfig(r.Context(), &cfg); err != nil {
		h.log.ErrorContext(r.Context(), "upsert postback config failed", slog.String("error", err.Error()))
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// clientIP 从请求中提取客户端 IP（优先读 X-Forwarded-For）。
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// 取第一个 IP（最接近客户端）
		if idx := len(xff); idx > 0 {
			for i := 0; i < idx; i++ {
				if xff[i] == ',' {
					return xff[:i]
				}
			}
			return xff
		}
	}
	return r.RemoteAddr
}
