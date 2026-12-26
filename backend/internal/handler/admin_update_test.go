package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"yingce/backend/internal/model"
)

func TestProgramUpdateStrictJSONAndOptionalCheck(t *testing.T) {
	router, svc, db, _ := newDiscoverHandlerTestRouter(t)
	RegisterAdminUpdateRoutes(router.Group("/api"), svc)
	admin := model.User{ID: "update-admin", Username: "update-admin", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	cookie := testSessionCookie(t, db, admin.ID)
	// No manager is configured: a valid request reaches the service and gets
	// 503, while malformed input must never reach it.
	for _, tc := range []struct {
		action, body string
		status       int
	}{
		{"check", "", http.StatusServiceUnavailable},
		{"check", `{"force":false}`, http.StatusServiceUnavailable},
		{"check", `{"force":"true"}`, http.StatusBadRequest},
		{"start", `{"targetVersion":"v1.2.3","source":"other"}`, http.StatusBadRequest},
		{"start", `{}`, http.StatusBadRequest},
		{"rollback", `{"reason":"test"}{}`, http.StatusBadRequest},
		{"rollback", `{"reason":""}`, http.StatusBadRequest},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/admin/system-update/"+tc.action, strings.NewReader(tc.body))
		req.AddCookie(cookie)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != tc.status || tc.status == http.StatusBadRequest && !strings.Contains(response.Body.String(), "请求参数格式无效") {
			t.Errorf("%s %q: status=%d body=%s", tc.action, tc.body, response.Code, response.Body.String())
		}
	}
}
