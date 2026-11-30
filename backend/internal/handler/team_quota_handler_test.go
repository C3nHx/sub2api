package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type stubTQSettingRepo struct {
	service.SettingRepository
	vals map[string]string
}

func (s *stubTQSettingRepo) GetValue(_ context.Context, k string) (string, error) {
	return s.vals[k], nil
}
func (s *stubTQSettingRepo) Set(_ context.Context, k, v string) error {
	s.vals[k] = v
	return nil
}

type stubTQAccountRepo struct {
	service.AccountRepository
	accs []service.Account
}

func (s *stubTQAccountRepo) ListByPlatform(_ context.Context, p string) ([]service.Account, error) {
	var out []service.Account
	for _, a := range s.accs {
		if a.Platform == p {
			out = append(out, a)
		}
	}
	return out, nil
}
func (s *stubTQAccountRepo) GetByID(_ context.Context, id int64) (*service.Account, error) {
	for i := range s.accs {
		if s.accs[i].ID == id {
			cp := s.accs[i]
			return &cp, nil
		}
	}
	return nil, nil
}
func (s *stubTQAccountRepo) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	return nil
}

type stubTQRepo struct {
	users        []service.TeamQuotaMemberUser
	usage        []service.TeamQuotaUserModelUsage
	trendBuckets []service.TeamQuotaTrendBucketRow
	transfers    []service.TeamQuotaTransfer
	prefs        map[int64]service.TeamQuotaMemberPref
	nextID       int64
}

func (r *stubTQRepo) InsertSample(_ context.Context, _ *service.TeamQuotaSample) error { return nil }
func (r *stubTQRepo) GetLatestSample(_ context.Context, _, _ int64) (*service.TeamQuotaSample, error) {
	return nil, nil
}
func (r *stubTQRepo) ListSamplesByEpoch(_ context.Context, _, _ int64, _ int) ([]service.TeamQuotaSample, error) {
	return nil, nil
}
func (r *stubTQRepo) ListDistinctCycleKeysBefore(_ context.Context, _, _ int64, _ string, _ int) ([]string, error) {
	return nil, nil
}
func (r *stubTQRepo) ListActiveUsers(_ context.Context) ([]service.TeamQuotaMemberUser, error) {
	return r.users, nil
}
func (r *stubTQRepo) QueryUserModelUsage(_ context.Context, _ int64, _, _ time.Time) ([]service.TeamQuotaUserModelUsage, error) {
	return r.usage, nil
}
func (r *stubTQRepo) QueryUserTrendBuckets(_ context.Context, _ int64, _, _ time.Time, _ string) ([]service.TeamQuotaTrendBucketRow, error) {
	return r.trendBuckets, nil
}
func (r *stubTQRepo) QueryIntervalModelSpend(_ context.Context, _ int64, _, _ time.Time) ([]service.TeamQuotaIntervalModelSpend, error) {
	return nil, nil
}
func (r *stubTQRepo) ListTransfersByCycles(_ context.Context, _ []string) ([]service.TeamQuotaTransfer, error) {
	return r.transfers, nil
}
func (r *stubTQRepo) ListPendingIncomingTransfers(_ context.Context, _ int64, _ string) ([]service.TeamQuotaTransfer, error) {
	return nil, nil
}
func (r *stubTQRepo) ListLoansToRepay(_ context.Context, _ string) ([]service.TeamQuotaTransfer, error) {
	return nil, nil
}
func (r *stubTQRepo) GetTransferByID(_ context.Context, id int64) (*service.TeamQuotaTransfer, error) {
	for i := range r.transfers {
		if r.transfers[i].ID == id {
			cp := r.transfers[i]
			return &cp, nil
		}
	}
	return nil, service.ErrTeamQuotaTransferNotFound
}
func (r *stubTQRepo) CreateTransfer(_ context.Context, tr *service.TeamQuotaTransfer) error {
	r.nextID++
	tr.ID = r.nextID
	r.transfers = append(r.transfers, *tr)
	return nil
}
func (r *stubTQRepo) UpdateTransferStatus(_ context.Context, id int64, exp, nxt service.TeamQuotaTransferStatus, at time.Time) (bool, error) {
	for i := range r.transfers {
		if r.transfers[i].ID == id && r.transfers[i].Status == exp {
			r.transfers[i].Status = nxt
			r.transfers[i].RespondedAt = &at
			return true, nil
		}
	}
	return false, nil
}
func (r *stubTQRepo) ListMemberPrefs(_ context.Context) (map[int64]service.TeamQuotaMemberPref, error) {
	return r.prefs, nil
}
func (r *stubTQRepo) UpsertMemberPref(_ context.Context, p service.TeamQuotaMemberPref) error {
	r.prefs[p.UserID] = p
	return nil
}

func TestTeamQuotaHandlersAndGatewayGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	resetAt := now.Add(4 * 24 * time.Hour)

	settings := &stubTQSettingRepo{vals: make(map[string]string)}
	accs := &stubTQAccountRepo{accs: []service.Account{{
		ID: 17, Name: "Pro 100", Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth,
		Status: service.StatusActive, Schedulable: true,
		Extra: map[string]any{
			"codex_7d_used_percent":   70.0,
			"codex_7d_window_minutes": 10080,
			"codex_7d_reset_at":       resetAt.Format(time.RFC3339),
			"codex_usage_updated_at":  now.Format(time.RFC3339),
		},
	}}}
	repo := &stubTQRepo{
		users: []service.TeamQuotaMemberUser{
			{ID: 1, Email: "a@local", Username: "A", Role: service.RoleAdmin, Status: service.StatusActive},
			{ID: 2, Email: "b@local", Username: "B", Role: service.RoleUser, Status: service.StatusActive},
		},
		usage: []service.TeamQuotaUserModelUsage{
			{UserID: 2, Model: "gpt-6.2-astra", Requests: 10, Tokens: 1000, TotalCost: 700, ActualCost: 700}, // 56% > 50%
		},
		prefs: make(map[int64]service.TeamQuotaMemberPref),
	}

	svc := service.NewTeamQuotaService(settings, accs, nil, repo)
	userH := NewTeamQuotaHandler(svc)
	adminH := adminhandler.NewTeamQuotaHandler(svc)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 1})
		c.Set(string(middleware2.ContextKeyUserRole), service.RoleAdmin)
		c.Next()
	})
	r.GET("/api/v1/user/team-quota/overview", userH.GetOverview)
	r.GET("/api/v1/user/team-quota/usage", userH.GetUsageWindow)
	r.POST("/api/v1/user/team-quota/reset-wish", userH.RecordResetWish)
	r.PUT("/api/v1/admin/team-quota/config", adminH.UpdateConfig)
	r.POST("/api/v1/admin/team-quota/epoch/reset", adminH.ResetEpoch)

	// 1. 获取用户总览
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/user/team-quota/overview", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"mode":"observe"`)

	// 2. 管理员切到 equal 模式
	body, _ := json.Marshal(map[string]any{"mode": "equal"})
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPut, "/api/v1/admin/team-quota/config", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w2, req2)
	require.Equal(t, http.StatusOK, w2.Code)
	require.Contains(t, w2.Body.String(), `"mode":"equal"`)

	// 3. 验证网关拦截逻辑：用户 2 已超 50% 上限 -> gpt-6.2-astra 返回 429，gpt-6-luna 放行
	gw := &OpenAIGatewayHandler{teamQuotaService: svc}
	apiKey := &service.APIKey{Group: &service.Group{Platform: service.PlatformOpenAI}}

	recBlocked := httptest.NewRecorder()
	cBlocked, _ := gin.CreateTestContext(recBlocked)
	cBlocked.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	rejected := gw.checkTeamQuotaAdmission(cBlocked, nil, apiKey, middleware2.AuthSubject{UserID: 2}, "gpt-6.2-astra", false, false)
	require.True(t, rejected)
	require.Equal(t, http.StatusTooManyRequests, recBlocked.Code)

	recAllowed := httptest.NewRecorder()
	cAllowed, _ := gin.CreateTestContext(recAllowed)
	cAllowed.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	rejectedLuna := gw.checkTeamQuotaAdmission(cAllowed, nil, apiKey, middleware2.AuthSubject{UserID: 2}, "gpt-6-luna", false, false)
	require.False(t, rejectedLuna)

	// 4. 管理员一键重置纪元
	epBody, _ := json.Marshal(map[string]any{"label": "Pro 100"})
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/admin/team-quota/epoch/reset", bytes.NewReader(epBody))
	req3.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w3, req3)
	require.Equal(t, http.StatusOK, w3.Code)
	require.Contains(t, w3.Body.String(), `"current_epoch":2`)

	// 5. 获取多时间窗用量分析（含汇总与趋势图载荷）
	w4 := httptest.NewRecorder()
	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/user/team-quota/usage?window=1d", nil)
	r.ServeHTTP(w4, req4)
	require.Equal(t, http.StatusOK, w4.Code)
	require.Contains(t, w4.Body.String(), `"window":"1d"`)
	require.Contains(t, w4.Body.String(), `"cost_per_million_tokens"`)

	// 6. 点击祈愿重置计数器
	w5 := httptest.NewRecorder()
	req5 := httptest.NewRequest(http.MethodPost, "/api/v1/user/team-quota/reset-wish", nil)
	r.ServeHTTP(w5, req5)
	require.Equal(t, http.StatusOK, w5.Code)
	require.Contains(t, w5.Body.String(), `"count":1`)
	require.Contains(t, w5.Body.String(), `"my_wished":true`)
}
