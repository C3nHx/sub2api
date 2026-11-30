package handler

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// TeamQuotaHandler 提供登录用户访问车队额度总览、P2P 赠送/借调与闲置共享设置的接口。
type TeamQuotaHandler struct {
	teamQuotaService *service.TeamQuotaService
}

// NewTeamQuotaHandler 创建用户端车队额度处理器。
func NewTeamQuotaHandler(teamQuotaService *service.TeamQuotaService) *TeamQuotaHandler {
	return &TeamQuotaHandler{teamQuotaService: teamQuotaService}
}

func extractTeamQuotaActor(c *gin.Context) (int64, bool, bool) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return 0, false, false
	}
	role, hasRole := middleware2.GetUserRoleFromContext(c)
	isAdmin := hasRole && strings.EqualFold(role, service.RoleAdmin)
	return subject.UserID, isAdmin, true
}

// GetOverview GET /api/v1/user/team-quota/overview
func (h *TeamQuotaHandler) GetOverview(c *gin.Context) {
	userID, isAdmin, ok := extractTeamQuotaActor(c)
	if !ok {
		return
	}
	includeExcluded := strings.EqualFold(strings.TrimSpace(c.Query("include_excluded")), "true") || c.Query("include_excluded") == "1"
	res, err := h.teamQuotaService.GetOverviewWithOptions(c.Request.Context(), userID, isAdmin, includeExcluded)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// GetUsageWindow GET /api/v1/user/team-quota/usage?window=reset|1d|24h|7d|30d
func (h *TeamQuotaHandler) GetUsageWindow(c *gin.Context) {
	userID, isAdmin, ok := extractTeamQuotaActor(c)
	if !ok {
		return
	}
	window := c.DefaultQuery("window", "reset")
	includeExcluded := strings.EqualFold(strings.TrimSpace(c.Query("include_excluded")), "true") || c.Query("include_excluded") == "1"
	res, err := h.teamQuotaService.GetUsageWindow(c.Request.Context(), userID, isAdmin, window, includeExcluded)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// RecordResetWish POST /api/v1/user/team-quota/reset-wish
func (h *TeamQuotaHandler) RecordResetWish(c *gin.Context) {
	userID, isAdmin, ok := extractTeamQuotaActor(c)
	if !ok {
		return
	}
	res, err := h.teamQuotaService.RecordResetWish(c.Request.Context(), userID, isAdmin)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// Refresh POST /api/v1/user/team-quota/refresh
func (h *TeamQuotaHandler) Refresh(c *gin.Context) {
	userID, isAdmin, ok := extractTeamQuotaActor(c)
	if !ok {
		return
	}
	res, err := h.teamQuotaService.RefreshNow(c.Request.Context(), userID, isAdmin, false)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// CreateTransfer POST /api/v1/user/team-quota/transfers
func (h *TeamQuotaHandler) CreateTransfer(c *gin.Context) {
	userID, _, ok := extractTeamQuotaActor(c)
	if !ok {
		return
	}
	var req service.CreateTeamQuotaTransferInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	res, err := h.teamQuotaService.CreateTransfer(c.Request.Context(), userID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// RespondTransfer POST /api/v1/user/team-quota/transfers/:id/respond
func (h *TeamQuotaHandler) RespondTransfer(c *gin.Context) {
	userID, isAdmin, ok := extractTeamQuotaActor(c)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid transfer id")
		return
	}
	var req service.RespondTeamQuotaTransferInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	res, err := h.teamQuotaService.RespondTransfer(c.Request.Context(), userID, isAdmin, id, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// UpdateSharePreference PUT /api/v1/user/team-quota/share-preference
func (h *TeamQuotaHandler) UpdateSharePreference(c *gin.Context) {
	userID, _, ok := extractTeamQuotaActor(c)
	if !ok {
		return
	}
	var req service.UpdateTeamQuotaSharePrefInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	res, err := h.teamQuotaService.UpdateSharePreference(c.Request.Context(), userID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}
