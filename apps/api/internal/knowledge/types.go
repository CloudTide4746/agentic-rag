package knowledge

import (
	"context"
	"errors"
	"io"
	"time"
)

var ErrUnavailable = errors.New("knowledge runtime unavailable")

type Base struct {
	ID          string    `json:"id"`
	OwnerID     uint      `json:"-"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	AgentID     uint64    `json:"-"`
	Status      string    `json:"status"`
	DocCount    int       `json:"doc_count"`
	ChunkCount  int       `json:"chunk_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Page struct {
	Items    []Base `json:"items"`
	Total    int64  `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

type Document struct {
	ID           string `json:"id"`
	FileName     string `json:"file_name"`
	FileType     string `json:"file_type"`
	Status       string `json:"status"`
	ChunkCount   int    `json:"chunk_count"`
	ErrorMessage string `json:"error_msg,omitempty"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type Chunk struct {
	ID          string `json:"id"`
	ChunkNo     int    `json:"chunk_no"`
	SectionPath string `json:"section_path"`
	Content     string `json:"content"`
	TokenCount  int    `json:"token_count"`
}

type ChunkPage struct {
	Items    []Chunk `json:"items"`
	Total    int     `json:"total"`
	Page     int     `json:"page"`
	PageSize int     `json:"page_size"`
}

type Repository interface {
	Create(context.Context, Base) error
	Get(context.Context, uint, string) (Base, error)
	List(context.Context, uint, int, int) ([]Base, int64, error)
	SetState(context.Context, uint, string, uint64, string) error
}

// Runtime is the external boundary, implemented by the internal HTTP adapter.
type Runtime interface {
	Ensure(context.Context, string) (uint64, error)
	Counts(context.Context, uint64) (int, int, error)
	Documents(context.Context, uint64) ([]Document, error)
	Upload(context.Context, uint64, string, io.Reader) (Document, error)
	Delete(context.Context, uint64, string) error
	Retry(context.Context, uint64, string) (Document, error)
	Chunks(context.Context, uint64, string, int, int) (ChunkPage, error)
}
