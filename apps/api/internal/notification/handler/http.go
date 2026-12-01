package handler

import (
	"net/http"
	"strconv"

	"teamflow/internal/infrastructure/httpx"
	"teamflow/internal/notification"

	"github.com/gin-gonic/gin"
)

func Register(group *gin.RouterGroup, app *notification.Service) {
	group.GET("/notifications", func(c *gin.Context) {
		page, size, ok := httpx.ParsePage(c)
		if !ok {
			return
		}
		result, err := app.List(c.Request.Context(), httpx.ActorID(c), page, size)
		if err != nil {
			httpx.WriteError(c, err)
			return
		}
		httpx.Success(c, http.StatusOK, result)
	})
	group.GET("/notifications/unread-count", func(c *gin.Context) {
		n, err := app.Unread(c.Request.Context(), httpx.ActorID(c))
		if err != nil {
			httpx.WriteError(c, err)
			return
		}
		httpx.Success(c, http.StatusOK, gin.H{"count": n})
	})
	group.PUT("/notifications/:id/read", func(c *gin.Context) {
		id, ok := httpx.PathID(c, "id")
		if !ok {
			return
		}
		if err := app.MarkRead(c.Request.Context(), httpx.ActorID(c), []string{strconv.FormatUint(uint64(id), 10)}); err != nil {
			httpx.WriteError(c, err)
			return
		}
		httpx.Success(c, http.StatusOK, gin.H{})
	})
	group.PUT("/notifications/read-batch", func(c *gin.Context) {
		var body struct {
			IDs []string `json:"ids"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			httpx.Fail(c, 400, "INVALID_ARGUMENT", "通知 ID 列表无效")
			return
		}
		if err := app.MarkRead(c.Request.Context(), httpx.ActorID(c), body.IDs); err != nil {
			httpx.WriteError(c, err)
			return
		}
		httpx.Success(c, http.StatusOK, gin.H{})
	})
}
