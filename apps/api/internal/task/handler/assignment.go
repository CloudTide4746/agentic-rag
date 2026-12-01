package handler

import (
	"net/http"
	"strconv"

	"teamflow/internal/infrastructure/httpx"
	"teamflow/internal/task"

	"github.com/gin-gonic/gin"
)

func RegisterAssignment(group *gin.RouterGroup, app *task.AssignmentService) {
	group.PATCH("/tasks/:id/assignee", func(c *gin.Context) {
		id, ok := httpx.PathID(c, "id")
		if !ok {
			return
		}
		var body struct {
			AssigneeID string `json:"assignee_id"`
			Version    *int   `json:"version"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || body.Version == nil {
			httpx.Fail(c, 400, "INVALID_ARGUMENT", "负责人和版本为必填项")
			return
		}
		assignee, err := strconv.ParseUint(body.AssigneeID, 10, 64)
		if err != nil || assignee == 0 || uint64(uint(assignee)) != assignee || strconv.FormatUint(assignee, 10) != body.AssigneeID {
			httpx.Fail(c, 400, "INVALID_ARGUMENT", "负责人 ID 无效")
			return
		}
		item, err := app.Assign(c.Request.Context(), task.AssignCommand{TaskID: id, ActorID: httpx.ActorID(c), AssigneeID: uint(assignee), Version: *body.Version})
		if err != nil {
			httpx.WriteError(c, err)
			return
		}
		httpx.Success(c, http.StatusOK, gin.H{"task": item})
	})
}
