package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"teamflow/internal/infrastructure/faults"
	"teamflow/internal/knowledge"
)

type Service struct {
	repo    knowledge.Repository
	runtime knowledge.Runtime
}

func New(repo knowledge.Repository, runtime knowledge.Runtime) *Service {
	return &Service{repo: repo, runtime: runtime}
}

func (s *Service) List(ctx context.Context, actor uint, page, size int) (knowledge.Page, error) {
	if actor == 0 {
		return knowledge.Page{}, faults.ErrUnauthenticated
	}
	items, total, err := s.repo.List(ctx, actor, page, size)
	if err != nil {
		return knowledge.Page{}, err
	}
	for i := range items {
		if items[i].Status != "active" {
			continue
		}
		items[i].DocCount, items[i].ChunkCount, err = s.runtime.Counts(ctx, items[i].AgentID)
		if err != nil {
			return knowledge.Page{}, err
		}
	}
	return knowledge.Page{Items: items, Total: total, Page: page, PageSize: size}, nil
}

func (s *Service) Create(ctx context.Context, actor uint, name, description string) (knowledge.Base, error) {
	name, description = strings.TrimSpace(name), strings.TrimSpace(description)
	if actor == 0 {
		return knowledge.Base{}, faults.ErrUnauthenticated
	}
	if name == "" || utf8.RuneCountInString(name) > 64 || utf8.RuneCountInString(description) > 255 {
		return knowledge.Base{}, faults.ErrValidation
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return knowledge.Base{}, err
	}
	now := time.Now().UTC()
	b := knowledge.Base{ID: "kb_" + hex.EncodeToString(random[:]), OwnerID: actor, Name: name, Description: description, Status: "creating", CreatedAt: now, UpdatedAt: now}
	if err := s.repo.Create(ctx, b); err != nil {
		return knowledge.Base{}, err
	}
	return s.Reconcile(ctx, actor, b.ID)
}

func (s *Service) Reconcile(ctx context.Context, actor uint, id string) (knowledge.Base, error) {
	b, err := s.repo.Get(ctx, actor, id)
	if err != nil {
		return b, err
	}
	if b.Status == "active" {
		return b, nil
	}
	agentID, err := s.runtime.Ensure(ctx, b.ID)
	if err != nil {
		state := "pending"
		if errors.Is(err, faults.ErrValidation) {
			state = "failed"
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if saveErr := s.repo.SetState(cleanup, actor, id, 0, state); saveErr != nil {
			return b, errors.Join(err, saveErr)
		}
		return b, err
	}
	if err = s.repo.SetState(ctx, actor, id, agentID, "active"); err != nil {
		return b, err
	}
	return s.repo.Get(ctx, actor, id)
}

// AuthorizedIDs is the public application boundary used by chat/retrieval.
func (s *Service) AuthorizedIDs(ctx context.Context, actor uint, ids []string) ([]string, error) {
	if len(ids) == 0 || len(ids) > 20 {
		return nil, faults.ErrValidation
	}
	seen := map[string]bool{}
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			return nil, faults.ErrValidation
		}
		seen[id] = true
		b, err := s.active(ctx, actor, id)
		if err != nil {
			return nil, err
		}
		result = append(result, strconv.FormatUint(b.AgentID, 10))
	}
	return result, nil
}

func (s *Service) active(ctx context.Context, actor uint, id string) (knowledge.Base, error) {
	if actor == 0 {
		return knowledge.Base{}, faults.ErrUnauthenticated
	}
	b, err := s.repo.Get(ctx, actor, id)
	if err != nil {
		return b, err
	}
	if b.Status != "active" || b.AgentID == 0 {
		return b, faults.ErrConflict
	}
	return b, nil
}

func (s *Service) Documents(ctx context.Context, actor uint, id string) ([]knowledge.Document, error) {
	b, err := s.active(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	return s.runtime.Documents(ctx, b.AgentID)
}

func (s *Service) Upload(ctx context.Context, actor uint, id, name string, size int64, file io.Reader) (knowledge.Document, error) {
	b, err := s.active(ctx, actor, id)
	if err != nil {
		return knowledge.Document{}, err
	}
	if size <= 0 || size > 20<<20 || strings.ContainsAny(name, "/\\\x00") || utf8.RuneCountInString(name) > 200 {
		return knowledge.Document{}, faults.ErrValidation
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".txt", ".pdf", ".docx":
	default:
		return knowledge.Document{}, faults.ErrValidation
	}
	return s.runtime.Upload(ctx, b.AgentID, name, file)
}

func (s *Service) Delete(ctx context.Context, actor uint, id, doc string) error {
	b, err := s.active(ctx, actor, id)
	if err != nil {
		return err
	}
	if !validDoc(doc) {
		return faults.ErrValidation
	}
	return s.runtime.Delete(ctx, b.AgentID, doc)
}

func (s *Service) Retry(ctx context.Context, actor uint, id, doc string) (knowledge.Document, error) {
	b, err := s.active(ctx, actor, id)
	if err != nil {
		return knowledge.Document{}, err
	}
	if !validDoc(doc) {
		return knowledge.Document{}, faults.ErrValidation
	}
	return s.runtime.Retry(ctx, b.AgentID, doc)
}

func (s *Service) Chunks(ctx context.Context, actor uint, id, doc string, page, size int) (knowledge.ChunkPage, error) {
	b, err := s.active(ctx, actor, id)
	if err != nil {
		return knowledge.ChunkPage{}, err
	}
	if !validDoc(doc) {
		return knowledge.ChunkPage{}, faults.ErrValidation
	}
	return s.runtime.Chunks(ctx, b.AgentID, doc, page, size)
}

func validDoc(id string) bool {
	n, e := strconv.ParseUint(id, 10, 64)
	return e == nil && n > 0 && strconv.FormatUint(n, 10) == id
}
