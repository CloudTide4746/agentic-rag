package httpx

import (
	"errors"
	"fmt"
	"net/http"

	agentrepo "teamflow/internal/chat/repository"
	"teamflow/internal/infrastructure/faults"
	"teamflow/internal/knowledge"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	RequestIDKey = "request_id"
	LoggerKey    = "logger"
)

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Success 使用统一成功响应结构返回数据和请求 ID。
// Success writes the platform success envelope.
func Success(c *gin.Context, status int, data any) {
	id, _ := c.Get(RequestIDKey)
	c.JSON(status, gin.H{"data": data, "request_id": id})
}

// Fail 使用统一错误响应结构返回错误及请求 ID，并终止请求链。
// Fail aborts the request chain with the platform error envelope.
func Fail(c *gin.Context, status int, code, message string) {
	id, _ := c.Get(RequestIDKey)
	c.AbortWithStatusJSON(status, gin.H{"error": errorBody{Code: code, Message: message}, "request_id": id})
}

// WriteError 将业务和上游错误映射为公开状态码及错误码，记录服务端错误类型。
// WriteError classifies a use-case error into the public status/code pair.
// Internal detail never reaches the response; it is logged with the request id.
func WriteError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	status, code, message := http.StatusInternalServerError, "INTERNAL", "服务器内部错误"
	switch {
	case errors.Is(err, faults.ErrNotificationUnavailable):
		status, code, message = http.StatusServiceUnavailable, "NOTIFICATION_UNAVAILABLE", "通知服务暂不可用，请重试"
	case errors.Is(err, knowledge.ErrUnavailable):
		status, code, message = http.StatusServiceUnavailable, "KNOWLEDGE_UNAVAILABLE", "知识库服务暂不可用；写入超时请先刷新核对结果"
	case errors.Is(err, faults.ErrAuthUnavailable):
		status, code, message = http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "认证服务暂不可用，请重试"
	case errors.Is(err, faults.ErrRefreshConflict):
		status, code, message = http.StatusConflict, "REFRESH_CONFLICT", "会话正在更新，请重试"
	case errors.Is(err, faults.ErrValidation):
		status, code, message = http.StatusBadRequest, "INVALID_ARGUMENT", "请求参数无效"
	case errors.Is(err, faults.ErrNotFound):
		status, code, message = http.StatusNotFound, "NOT_FOUND", "资源不存在"
	case errors.Is(err, faults.ErrForbidden):
		status, code, message = http.StatusForbidden, "FORBIDDEN", "无访问权限"
	case errors.Is(err, faults.ErrConflict):
		status, code, message = http.StatusConflict, "CONFLICT", "资源冲突"
	case errors.Is(err, faults.ErrUnauthenticated):
		status, code, message = http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录"
	// Agent runtime failures become stable public codes so the browser never
	// sees internal Agent detail (ADR-0003 "错误映射").
	case errors.Is(err, agentrepo.ErrAgentRejected):
		status, code, message = http.StatusBadGateway, "AGENT_REJECTED", "问答服务拒绝了本次请求"
	case errors.Is(err, agentrepo.ErrAgentTimeout):
		status, code, message = http.StatusGatewayTimeout, "AGENT_TIMEOUT", "问答服务响应超时"
	case errors.Is(err, agentrepo.ErrAgentUnavailable), errors.Is(err, agentrepo.ErrAgentUnreachable):
		status, code, message = http.StatusServiceUnavailable, "AGENT_UNAVAILABLE", "问答服务暂不可用"
	}
	if status >= http.StatusInternalServerError {
		logger, _ := c.Get(LoggerKey)
		if logger, ok := logger.(*zap.Logger); ok {
			id, _ := c.Get(RequestIDKey)
			logger.Error("internal API request failure", zap.Any("request_id", id), zap.String("code", code), zap.String("error_type", fmt.Sprintf("%T", err)))
		}
	}
	Fail(c, status, code, message)
}
