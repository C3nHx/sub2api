package handler

import (
	"net/http"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// checkTeamQuotaAdmission 在 OpenAI HTTP 入口校验车队额度准入策略。
// 返回 true 表示请求已被拦截并写出错误响应，调用方应立即 return。
func (h *OpenAIGatewayHandler) checkTeamQuotaAdmission(
	c *gin.Context,
	reqLog *zap.Logger,
	apiKey *service.APIKey,
	subject middleware2.AuthSubject,
	reqModel string,
	anthropicFormat bool,
	streamStarted bool,
) bool {
	if h == nil || h.teamQuotaService == nil {
		return false
	}
	platform := service.QuotaPlatform(c.Request.Context(), apiKey)
	decision, err := h.teamQuotaService.CheckRequestAdmission(c.Request.Context(), subject.UserID, platform, reqModel)
	if err != nil || decision == nil || decision.Allowed {
		return false
	}
	if reqLog != nil {
		reqLog.Info("openai.team_quota_rejected",
			zap.String("mode", string(decision.Mode)),
			zap.String("model", reqModel),
			zap.Float64("user_used_pct", decision.UserUsedPct),
			zap.Float64("user_effective_pct", decision.UserEffectivePct),
			zap.Float64("global_used_pct", decision.GlobalUsedPct),
		)
	}
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
	if anthropicFormat {
		h.anthropicStreamingAwareError(c, http.StatusTooManyRequests, "rate_limit_error", decision.Reason, streamStarted)
	} else {
		h.handleStreamingAwareError(c, http.StatusTooManyRequests, "rate_limit_error", decision.Reason, streamStarted)
	}
	return true
}

// checkTeamQuotaAdmissionWS 在 OpenAI WebSocket 首帧校验车队额度准入策略。
func (h *OpenAIGatewayHandler) checkTeamQuotaAdmissionWS(
	c *gin.Context,
	wsConn *coderws.Conn,
	reqLog *zap.Logger,
	apiKey *service.APIKey,
	subject middleware2.AuthSubject,
	reqModel string,
) bool {
	if h == nil || h.teamQuotaService == nil {
		return false
	}
	platform := service.QuotaPlatform(c.Request.Context(), apiKey)
	decision, err := h.teamQuotaService.CheckRequestAdmission(c.Request.Context(), subject.UserID, platform, reqModel)
	if err != nil || decision == nil || decision.Allowed {
		return false
	}
	if reqLog != nil {
		reqLog.Info("openai.ws_team_quota_rejected",
			zap.String("mode", string(decision.Mode)),
			zap.String("model", reqModel),
			zap.Float64("user_used_pct", decision.UserUsedPct),
			zap.Float64("user_effective_pct", decision.UserEffectivePct),
		)
	}
	service.MarkOpsClientBusinessLimited(c, service.OpsClientBusinessLimitedReasonLocalModelConfiguration)
	closeOpenAIClientWS(wsConn, coderws.StatusPolicyViolation, decision.Reason)
	return true
}
