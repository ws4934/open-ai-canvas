package handler

import (
	"errors"
	"io"

	"yingce/backend/internal/model"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

func RegisterAdminUpdateRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/admin/system-update", withUser(svc, func(c *gin.Context, actor *model.User) {
		status, err := svc.AdminUpdateStatus(c.Request.Context(), actor)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, status)
	}))
	r.POST("/admin/system-update/check", withUser(svc, func(c *gin.Context, actor *model.User) {
		var request struct {
			Force *bool `json:"force"`
		}
		if err := decodeStrictJSON(c, &request, 1024); err != nil && !errors.Is(err, io.EOF) {
			failBind(c, err)
			return
		}
		force := request.Force == nil || *request.Force
		status, err := svc.AdminCheckUpdate(c.Request.Context(), actor, force)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, status)
	}))
	r.POST("/admin/system-update/start", withUser(svc, func(c *gin.Context, actor *model.User) {
		var request struct {
			TargetVersion string `json:"targetVersion" binding:"required"`
		}
		if err := decodeStrictJSON(c, &request, 16<<10); err != nil {
			failBind(c, err)
			return
		}
		if err := binding.Validator.ValidateStruct(&request); err != nil {
			failBind(c, err)
			return
		}
		status, err := svc.AdminStartUpdate(c.Request.Context(), actor, request.TargetVersion)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, status)
	}))
	r.POST("/admin/system-update/rollback", withUser(svc, func(c *gin.Context, actor *model.User) {
		var request struct {
			Reason string `json:"reason" binding:"required"`
		}
		if err := decodeStrictJSON(c, &request, 16<<10); err != nil {
			failBind(c, err)
			return
		}
		if err := binding.Validator.ValidateStruct(&request); err != nil {
			failBind(c, err)
			return
		}
		status, err := svc.AdminRollbackUpdate(c.Request.Context(), actor, request.Reason)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, status)
	}))
}
