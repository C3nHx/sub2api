package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// TeamQuotaHandler 提供管理端「车队额度」策略配置、纪元重置、即时刷新与额度调整接口。
type TeamQuotaHandler struct {
	teamQuotaService *service.TeamQuotaService
}

// NewTeamQuotaHandler 创建管理端车队额度处理器。
func NewTeamQuotaHandler(teamQuotaService *service.TeamQuotaService) *TeamQuotaHandler {
	return &TeamQuotaHandler{teamQuotaService: teamQuotaService}
}

func extractAdminTeamQuotaUserID(c *gin.Context) int64 {
	if subject, ok := middleware2.GetAuthSubjectFromContext(c); ok && subject.UserID > 0 {
		return subject.UserID
	}
	return 0
}

// GetConfig GET /api/v1/admin/team-quota/config
func (h *TeamQuotaHandler) GetConfig(c *gin.Context) {
	res, err := h.teamQuotaService.GetAdminConfig(c.Request.Context(), extractAdminTeamQuotaUserID(c))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// UpdateConfig PUT /api/v1/admin/team-quota/config
func (h *TeamQuotaHandler) UpdateConfig(c *gin.Context) {
	var req service.UpdateTeamQuotaConfigInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	res, err := h.teamQuotaService.UpdateAdminConfig(c.Request.Context(), extractAdminTeamQuotaUserID(c), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// ResetEpoch POST /api/v1/admin/team-quota/epoch/reset
func (h *TeamQuotaHandler) ResetEpoch(c *gin.Context) {
	var req service.ResetTeamQuotaEpochInput
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			response.BadRequest(c, "Invalid request: "+err.Error())
			return
		}
	}
	res, err := h.teamQuotaService.ResetEpoch(c.Request.Context(), extractAdminTeamQuotaUserID(c), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// Refresh POST /api/v1/admin/team-quota/refresh
func (h *TeamQuotaHandler) Refresh(c *gin.Context) {
	res, err := h.teamQuotaService.RefreshNow(c.Request.Context(), extractAdminTeamQuotaUserID(c), true, true)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// AdminAdjustTransfer POST /api/v1/admin/team-quota/transfers/adjust
func (h *TeamQuotaHandler) AdminAdjustTransfer(c *gin.Context) {
	var req service.AdminAdjustTeamQuotaTransferInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	res, err := h.teamQuotaService.AdminAdjustTransfer(c.Request.Context(), extractAdminTeamQuotaUserID(c), req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}
