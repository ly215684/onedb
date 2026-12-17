// Package api 暴露给前端的 MyGo 绑定服务。
package api

import (
	"github.com/egoist/mygo"

	"github.com/ly215684/onedb/internal/db"
	"github.com/ly215684/onedb/internal/store"
)

// API 汇总所有绑定服务。
type API struct {
	Manager  *db.Manager
	Store    *store.Store
	Conn     *ConnService
	Tree     *TreeService
	Db       *DBService
	Sql      *SQLService
	Mongo    *MongoService
	Redis    *RedisService
	Settings *SettingsService
	App      *AppService
	Updater  *UpdaterService
	// Workspace 查询历史与 SQL 片段。
	Workspace *WorkspaceService
	// Import CSV / Excel 整表导入。
	Import *ImportService
}

// New 创建全部服务。
func New() *API {
	manager := db.NewManager()
	dataStore := store.New()
	return &API{
		Manager:  manager,
		Store:    dataStore,
		Conn:     &ConnService{manager: manager, store: dataStore},
		Tree:     &TreeService{manager: manager},
		Db:       &DBService{manager: manager},
		Sql:      &SQLService{manager: manager},
		Mongo:    &MongoService{manager: manager},
		Redis:    &RedisService{manager: manager},
		Settings: &SettingsService{store: dataStore},
		App:      &AppService{},
		Updater:  &UpdaterService{},
		Workspace: &WorkspaceService{store: dataStore},
		Import:    &ImportService{manager: manager},
	}
}

// Close 释放所有连接。
func (a *API) Close() {
	a.Manager.CloseAll()
}

// SetWindow 把主窗口交给导入服务，供文件对话框作为父窗口。
func (a *API) SetWindow(win *mygo.Window) {
	a.Import.win = win
}