// Package store 负责连接配置与设置的 JSON 持久化，并迁移旧 Electron 版本的数据。
package store

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"

	"github.com/ly215684/onedb/internal/model"
)

const (
	connectionsFile = "connections.json"
	settingsFile    = "settings.json"
	historyFile     = "query-history.json"
	snippetsFile    = "snippets.json"
	storeDirName    = "onedb-store"
	// MaxHistory 查询历史保留条数上限。
	MaxHistory = 200
)

// Store 是懒初始化的 JSON 存储。
type Store struct {
	once sync.Once
	dir  string
}

// New 创建一个 Store。
func New() *Store { return &Store{} }

// ensure 解析数据目录并在首次使用时迁移旧版本数据。
func (s *Store) ensure() {
	s.once.Do(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil || dir == "" {
			if cfg, cfgErr := os.UserConfigDir(); cfgErr == nil {
				dir = filepath.Join(cfg, "onedb")
			}
		}
		s.dir = filepath.Join(dir, storeDirName)
		if err := os.MkdirAll(s.dir, 0o755); err != nil {
			return
		}
		s.migrateLegacy()
	})
}

// legacyDir 返回旧 Electron 版本的数据目录（%APPDATA%\onedb\onedb-store 等）。
func legacyDir() string {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(cfg, "onedb", storeDirName)
}

// migrateLegacy 在目标文件缺失时，从旧 Electron 目录复制同名文件；不删除旧数据。
func (s *Store) migrateLegacy() {
	legacy := legacyDir()
	if legacy == "" || legacy == s.dir {
		return
	}
	for _, name := range []string{connectionsFile, settingsFile} {
		dst := filepath.Join(s.dir, name)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		src := filepath.Join(legacy, name)
		if err := copyFile(src, dst); err != nil {
			continue
		}
		_ = os.Chmod(dst, 0o644)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (s *Store) path(name string) string {
	s.ensure()
	return filepath.Join(s.dir, name)
}

// read 读取 JSON 到 dst，文件缺失或损坏时保持 dst 不变。
func (s *Store) read(name string, dst any) error {
	data, err := os.ReadFile(s.path(name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return json.Unmarshal(data, dst)
}

// write 以临时文件 + rename 原子写入。
func (s *Store) write(name string, v any) error {
	s.ensure()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, name+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, filepath.Join(s.dir, name))
}

// LoadConnections 读取连接列表。
func (s *Store) LoadConnections() ([]model.ConnectionConfig, error) {
	list := []model.ConnectionConfig{}
	if err := s.read(connectionsFile, &list); err != nil {
		return []model.ConnectionConfig{}, nil
	}
	if list == nil {
		list = []model.ConnectionConfig{}
	}
	return list, nil
}

// SaveConnections 写入连接列表。
func (s *Store) SaveConnections(list []model.ConnectionConfig) error {
	if list == nil {
		list = []model.ConnectionConfig{}
	}
	return s.write(connectionsFile, list)
}

// LoadSettings 读取设置并与默认值合并。
func (s *Store) LoadSettings() model.AppSettings {
	settings := model.DefaultSettings()
	_ = s.read(settingsFile, &settings)
	return settings
}

// SaveSettings 写入设置。
func (s *Store) SaveSettings(settings model.AppSettings) error {
	return s.write(settingsFile, settings)
}

// LoadHistory 读取查询历史。
func (s *Store) LoadHistory() []model.QueryHistoryEntry {
	list := []model.QueryHistoryEntry{}
	if err := s.read(historyFile, &list); err != nil || list == nil {
		return []model.QueryHistoryEntry{}
	}
	return list
}

// SaveHistory 写入查询历史。
func (s *Store) SaveHistory(list []model.QueryHistoryEntry) error {
	if list == nil {
		list = []model.QueryHistoryEntry{}
	}
	return s.write(historyFile, list)
}

// AppendHistory 头部插入一条历史并截断到上限。
func (s *Store) AppendHistory(entry model.QueryHistoryEntry, max int) error {
	if max <= 0 {
		max = MaxHistory
	}
	list := append([]model.QueryHistoryEntry{entry}, s.LoadHistory()...)
	if len(list) > max {
		list = list[:max]
	}
	return s.SaveHistory(list)
}

// ClearHistory 清空查询历史。
func (s *Store) ClearHistory() error {
	return s.SaveHistory([]model.QueryHistoryEntry{})
}

// LoadSnippets 读取 SQL 片段。
func (s *Store) LoadSnippets() []model.SqlSnippet {
	list := []model.SqlSnippet{}
	if err := s.read(snippetsFile, &list); err != nil || list == nil {
		return []model.SqlSnippet{}
	}
	return list
}

// SaveSnippets 写入 SQL 片段。
func (s *Store) SaveSnippets(list []model.SqlSnippet) error {
	if list == nil {
		list = []model.SqlSnippet{}
	}
	return s.write(snippetsFile, list)
}