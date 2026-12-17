package api

import (
	"context"
	"fmt"
	"time"

	"github.com/ly215684/onedb/internal/model"
	"github.com/ly215684/onedb/internal/store"
)

// WorkspaceService 提供查询历史与 SQL 片段。
type WorkspaceService struct {
	store *store.Store
}

// History 返回查询历史。
func (s *WorkspaceService) History(ctx context.Context) ([]model.QueryHistoryEntry, error) {
	return s.store.LoadHistory(), nil
}

// AppendHistory 追加一条查询历史。
func (s *WorkspaceService) AppendHistory(ctx context.Context, entry model.QueryHistoryEntry) (bool, error) {
	if entry.ID == "" {
		entry.ID = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	if entry.CreatedAt == 0 {
		entry.CreatedAt = time.Now().UnixMilli()
	}
	if err := s.store.AppendHistory(entry, store.MaxHistory); err != nil {
		return false, err
	}
	return true, nil
}

// ClearHistory 清空查询历史。
func (s *WorkspaceService) ClearHistory(ctx context.Context) (bool, error) {
	if err := s.store.ClearHistory(); err != nil {
		return false, err
	}
	return true, nil
}

// Snippets 返回 SQL 片段列表。
func (s *WorkspaceService) Snippets(ctx context.Context) ([]model.SqlSnippet, error) {
	return s.store.LoadSnippets(), nil
}

// SaveSnippet 新增或更新一个片段。
func (s *WorkspaceService) SaveSnippet(ctx context.Context, snippet model.SqlSnippet) (model.SqlSnippet, error) {
	list := s.store.LoadSnippets()
	if snippet.ID == "" {
		snippet.ID = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	if snippet.CreatedAt == 0 {
		snippet.CreatedAt = time.Now().UnixMilli()
	}
	replaced := false
	for i := range list {
		if list[i].ID == snippet.ID {
			list[i] = snippet
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, snippet)
	}
	if err := s.store.SaveSnippets(list); err != nil {
		return model.SqlSnippet{}, err
	}
	return snippet, nil
}

// DeleteSnippet 删除一个片段。
func (s *WorkspaceService) DeleteSnippet(ctx context.Context, id string) (bool, error) {
	list := s.store.LoadSnippets()
	next := make([]model.SqlSnippet, 0, len(list))
	for _, item := range list {
		if item.ID != id {
			next = append(next, item)
		}
	}
	if err := s.store.SaveSnippets(next); err != nil {
		return false, err
	}
	return true, nil
}