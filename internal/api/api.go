// Package api 暴露给前端的 MyGo 绑定服务。
package api

import (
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
	}
}

// Close 释放所有连接。
func (a *API) Close() {
	a.Manager.CloseAll()
}