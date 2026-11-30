package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"teamflow/internal/infrastructure/httpx"
)

const refreshCookie = "teamflow_refresh"
const cookiePath = "/api/v1/auth"

type CookieConfig struct {
	AllowedOrigins []string
	AllowInsecure  bool
}

func (h *Handler) trustedMutation(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	if c.GetHeader("X-CSRF-Guard") == "1" {
		for _, origin := range h.cookies.AllowedOrigins {
			if origin != "" && c.GetHeader("Origin") == origin {
				return true
			}
		}
	}
	httpx.Fail(c, http.StatusForbidden, "CSRF_REJECTED", "请求来源不受信任，请从应用页面重试")
	return false
}

func (h *Handler) setCookie(c *gin.Context, credential string, expires time.Time, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: refreshCookie, Value: credential, Path: cookiePath, HttpOnly: true, Secure: !h.cookies.AllowInsecure, SameSite: http.SameSiteLaxMode, Expires: expires, MaxAge: maxAge})
}

func (h *Handler) sessionResponse(c *gin.Context, result *SessionResult) {
	c.Header("Cache-Control", "no-store")
	h.setCookie(c, result.RefreshCredential, result.RefreshExpiresAt, max(1, int(time.Until(result.RefreshExpiresAt).Seconds())))
	httpx.Success(c, http.StatusOK, result.Response)
}

func (h *Handler) refresh(c *gin.Context) {
	if !h.trustedMutation(c) {
		return
	}
	credential, _ := c.Cookie(refreshCookie)
	result, err := h.app.(SessionHandler).Refresh(c.Request.Context(), credential)
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	h.sessionResponse(c, result)
}

func (h *Handler) logout(c *gin.Context) {
	if !h.trustedMutation(c) {
		return
	}
	credential, _ := c.Cookie(refreshCookie)
	if err := h.app.(SessionHandler).Logout(c.Request.Context(), credential); err != nil {
		httpx.WriteError(c, err)
		return
	}
	h.setCookie(c, "", time.Unix(1, 0), -1)
	httpx.Success(c, http.StatusOK, gin.H{})
}

func (h *Handler) me(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	parts := strings.SplitN(c.GetHeader("Authorization"), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		httpx.Fail(c, 401, "UNAUTHENTICATED", "请先登录")
		return
	}
	user, err := h.app.(SessionHandler).CurrentUser(c.Request.Context(), parts[1])
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.Success(c, http.StatusOK, user)
}
