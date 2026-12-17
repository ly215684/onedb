// OneDB 是基于 Go + MyGo 的多数据库管理工具。
package main

import (
	"log"

	"github.com/egoist/mygo"

	"github.com/ly215684/onedb/internal/api"
)

func main() {
	app := api.New()

	mygo.BindAs("Conn", app.Conn)
	mygo.BindAs("Tree", app.Tree)
	mygo.BindAs("Db", app.Db)
	mygo.BindAs("Sql", app.Sql)
	mygo.BindAs("Mongo", app.Mongo)
	mygo.BindAs("Redis", app.Redis)
	mygo.BindAs("Settings", app.Settings)
	mygo.BindAs("App", app.App)
	mygo.BindAs("Updater", app.Updater)
	mygo.BindAs("Workspace", app.Workspace)
	mygo.BindAs("Import", app.Import)

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "OneDB",
			URL:             "/",
			Width:           1440,
			Height:          900,
			MinWidth:        1024,
			MinHeight:       640,
			Frameless:       true,
			Maximized:       true, // 默认以最大化打开，仍可还原、拖动和缩放
			BackgroundColor: "#F4F6F9",
			AutoHideMenuBar: true,
		})
		app.SetWindow(win)
		installContextMenuLocalization(win, func() string {
			return string(app.Store.LoadSettings().Language)
		})
		mygo.BindWindowControls()
		api.StartAutoUpdateCheck(app.Updater)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	app.Close()
}
