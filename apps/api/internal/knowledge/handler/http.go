package handler

import (
	"context"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"teamflow/internal/infrastructure/httpx"
	"teamflow/internal/knowledge"
)

type Application interface {
	List(context.Context, uint, int, int) (knowledge.Page, error)
	Create(context.Context, uint, string, string) (knowledge.Base, error)
	Reconcile(context.Context, uint, string) (knowledge.Base, error)
	Documents(context.Context, uint, string) ([]knowledge.Document, error)
	Upload(context.Context, uint, string, string, int64, io.Reader) (knowledge.Document, error)
	Delete(context.Context, uint, string, string) error
	Retry(context.Context, uint, string, string) (knowledge.Document, error)
	Chunks(context.Context, uint, string, string, int, int) (knowledge.ChunkPage, error)
}

type Handler struct{ app Application }

func New(app Application) *Handler { return &Handler{app: app} }
func (h *Handler) Register(group *gin.RouterGroup) {
	group.GET("/knowledge-bases", h.list)
	group.POST("/knowledge-bases", h.create)
	group.POST("/knowledge-bases/:kb/reconcile", h.reconcile)
	group.GET("/knowledge-bases/:kb/documents", h.documents)
	group.POST("/knowledge-bases/:kb/documents", h.upload)
	group.DELETE("/knowledge-bases/:kb/documents/:doc", h.remove)
	group.POST("/knowledge-bases/:kb/documents/:doc/retry", h.retry)
	group.GET("/knowledge-bases/:kb/documents/:doc/chunks", h.chunks)
}
func respond(c *gin.Context, status int, data any, err error) {
	if err != nil {
		httpx.WriteError(c, err)
		return
	}
	httpx.Success(c, status, data)
}
func (h *Handler) list(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		return
	}
	data, err := h.app.List(c.Request.Context(), httpx.ActorID(c), page, size)
	respond(c, 200, data, err)
}
func (h *Handler) create(c *gin.Context) {
	var body struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		httpx.Fail(c, 400, "INVALID_ARGUMENT", "请输入有效的知识库名称和描述")
		return
	}
	data, err := h.app.Create(c.Request.Context(), httpx.ActorID(c), body.Name, body.Description)
	respond(c, 201, data, err)
}
func (h *Handler) reconcile(c *gin.Context) {
	data, err := h.app.Reconcile(c.Request.Context(), httpx.ActorID(c), c.Param("kb"))
	respond(c, 200, data, err)
}
func (h *Handler) documents(c *gin.Context) {
	data, err := h.app.Documents(c.Request.Context(), httpx.ActorID(c), c.Param("kb"))
	respond(c, 200, data, err)
}
func (h *Handler) upload(c *gin.Context) {
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "INVALID_UPLOAD", "上传格式无效或超过大小限制")
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	}
	files := c.Request.MultipartForm.File["file"]
	if len(files) != 1 {
		httpx.Fail(c, 400, "INVALID_UPLOAD", "每次请求上传一个文件")
		return
	}
	file, err := files[0].Open()
	if err != nil {
		httpx.Fail(c, 400, "INVALID_UPLOAD", "无法读取上传文件")
		return
	}
	defer file.Close()
	data, err := h.app.Upload(c.Request.Context(), httpx.ActorID(c), c.Param("kb"), files[0].Filename, files[0].Size, file)
	respond(c, 202, data, err)
}
func (h *Handler) remove(c *gin.Context) {
	err := h.app.Delete(c.Request.Context(), httpx.ActorID(c), c.Param("kb"), c.Param("doc"))
	respond(c, 200, struct{}{}, err)
}
func (h *Handler) retry(c *gin.Context) {
	data, err := h.app.Retry(c.Request.Context(), httpx.ActorID(c), c.Param("kb"), c.Param("doc"))
	respond(c, 202, data, err)
}
func (h *Handler) chunks(c *gin.Context) {
	page, size, ok := httpx.ParsePage(c)
	if !ok {
		return
	}
	data, err := h.app.Chunks(c.Request.Context(), httpx.ActorID(c), c.Param("kb"), c.Param("doc"), page, size)
	respond(c, 200, data, err)
}
