package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"teamflow/internal/infrastructure/faults"
	"teamflow/internal/knowledge"
)

type Runtime struct {
	base, token string
	client      *http.Client
}

func NewRuntime(base, token string) *Runtime {
	return &Runtime{base: strings.TrimRight(base, "/"), token: token, client: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (r *Runtime) call(ctx context.Context, method, path string, body io.Reader, contentType string, target any) error {
	if r.base == "" || r.token == "" {
		return knowledge.ErrUnavailable
	}
	endpoint, err := url.JoinPath(r.base, "/internal/rag/knowledge-bases", path)
	if err != nil {
		return knowledge.ErrUnavailable
	}
	// Path is composed only of validated identifiers and fixed route segments.
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-Agent-Token", r.token)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return knowledge.ErrUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 400, 413, 422:
		return faults.ErrValidation
	case 404:
		return faults.ErrNotFound
	case 409:
		return faults.ErrConflict
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return knowledge.ErrUnavailable
	}
	if target == nil {
		_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		return err
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
	if err != nil || len(data) > 8<<20 {
		return knowledge.ErrUnavailable
	}
	if err = json.Unmarshal(data, target); err != nil {
		return knowledge.ErrUnavailable
	}
	return nil
}

func (r *Runtime) Ensure(ctx context.Context, operation string) (uint64, error) {
	data, err := json.Marshal(map[string]string{"operation_id": operation})
	if err != nil {
		return 0, err
	}
	var result struct {
		ID uint64 `json:"id"`
	}
	if err = r.call(ctx, "POST", "ensure", bytes.NewReader(data), "application/json", &result); err != nil {
		return 0, err
	}
	if result.ID == 0 {
		return 0, knowledge.ErrUnavailable
	}
	return result.ID, nil
}

func (r *Runtime) Counts(ctx context.Context, id uint64) (int, int, error) {
	var result struct {
		Docs   int `json:"doc_count"`
		Chunks int `json:"chunk_count"`
	}
	err := r.call(ctx, "GET", strconv.FormatUint(id, 10), nil, "", &result)
	return result.Docs, result.Chunks, err
}

type document struct {
	ID           uint64  `json:"id"`
	FileName     string  `json:"file_name"`
	FileType     string  `json:"file_type"`
	Status       string  `json:"status"`
	ChunkCount   int     `json:"chunk_count"`
	ErrorMessage *string `json:"error_msg"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

func (d document) public() knowledge.Document {
	result := knowledge.Document{ID: strconv.FormatUint(d.ID, 10), FileName: d.FileName, FileType: d.FileType, Status: d.Status, ChunkCount: d.ChunkCount, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
	if d.Status == "failed" {
		result.ErrorMessage = "文档处理失败，请检查文件内容与依赖后重试。"
	}
	return result
}
func documentsPath(id uint64) string { return strconv.FormatUint(id, 10) + "/documents" }

func (r *Runtime) Documents(ctx context.Context, id uint64) ([]knowledge.Document, error) {
	var rows []document
	if err := r.call(ctx, "GET", documentsPath(id), nil, "", &rows); err != nil {
		return nil, err
	}
	result := make([]knowledge.Document, 0, len(rows))
	for _, row := range rows {
		result = append(result, row.public())
	}
	return result, nil
}

func (r *Runtime) Upload(ctx context.Context, id uint64, name string, file io.Reader) (knowledge.Document, error) {
	// Request size is already bounded by the handler; retain streaming here.
	reader, writer := io.Pipe()
	form := multipart.NewWriter(writer)
	finished := make(chan error, 1)
	go func() {
		part, err := form.CreateFormFile("file", name)
		if err == nil {
			_, err = io.Copy(part, file)
		}
		if err == nil {
			err = form.Close()
		}
		_ = writer.CloseWithError(err)
		finished <- err
	}()
	var result document
	err := r.call(ctx, "POST", documentsPath(id), reader, form.FormDataContentType(), &result)
	_ = reader.CloseWithError(err)
	writeErr := <-finished
	if err != nil || writeErr != nil {
		return knowledge.Document{}, errors.Join(err, writeErr)
	}
	return result.public(), nil
}

func (r *Runtime) Delete(ctx context.Context, id uint64, doc string) error {
	return r.call(ctx, "DELETE", documentsPath(id)+"/"+doc, nil, "", nil)
}
func (r *Runtime) Retry(ctx context.Context, id uint64, doc string) (knowledge.Document, error) {
	var result document
	err := r.call(ctx, "POST", documentsPath(id)+"/"+doc+"/retry", nil, "", &result)
	return result.public(), err
}
func (r *Runtime) Chunks(ctx context.Context, id uint64, doc string, page, size int) (knowledge.ChunkPage, error) {
	var result struct {
		Items []struct {
			ID          uint64 `json:"id"`
			ChunkNo     int    `json:"chunk_no"`
			SectionPath string `json:"section_path"`
			Content     string `json:"content"`
			TokenCount  int    `json:"token_count"`
		} `json:"items"`
		Total    int `json:"total"`
		Page     int `json:"page"`
		PageSize int `json:"page_size"`
	}
	// Pagination uses fixed path segments, avoiding URL query/path ambiguity.
	path := fmt.Sprintf("%s/%s/chunks/page/%d/%d", documentsPath(id), doc, page, size)
	if err := r.call(ctx, "GET", path, nil, "", &result); err != nil {
		return knowledge.ChunkPage{}, err
	}
	items := make([]knowledge.Chunk, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, knowledge.Chunk{ID: strconv.FormatUint(item.ID, 10), ChunkNo: item.ChunkNo, SectionPath: item.SectionPath, Content: item.Content, TokenCount: item.TokenCount})
	}
	return knowledge.ChunkPage{Items: items, Total: result.Total, Page: result.Page, PageSize: result.PageSize}, nil
}
