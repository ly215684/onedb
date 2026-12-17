// 本地化 WebView 自带的右键菜单，避免中文界面出现英文菜单项。
package main

import (
	"github.com/egoist/mygo"
)

// zhContextMenuLabels 按 WebView 菜单项 ID 映射中文。
var zhContextMenuLabels = map[string]string{
	"back":                 "后退",
	"forward":              "前进",
	"reload":               "刷新",
	"stop":                 "停止",
	"inspect":              "检查元素",
	"undo":                 "撤销",
	"redo":                 "重做",
	"cut":                  "剪切",
	"copy":                 "复制",
	"paste":                "粘贴",
	"pasteAndMatchStyle":   "粘贴并匹配样式",
	"delete":               "删除",
	"selectAll":            "全选",
	"print":                "打印",
	"saveAs":               "另存为",
	"openLink":             "打开链接",
	"openLinkInNewWindow":  "在新窗口打开链接",
	"downloadLink":         "下载链接",
	"copyLink":             "复制链接地址",
	"openImageInNewWindow": "在新窗口打开图像",
	"downloadImage":        "图片另存为",
	"copyImage":            "复制图像",
	"copyImageURL":         "复制图像地址",
	"openFrameInNewWindow": "在新窗口打开框架",
	"searchWeb":            "在网页中搜索",
	"share":                "分享",
	"emoji":                "表情符号",
	"lookUp":               "查询",
	"mediaControls":        "显示媒体控件",
	"mediaLoop":            "循环播放",
	"mediaFullScreen":      "全屏",
	"pictureInPicture":     "画中画",
	"openMediaInNewWindow": "在新窗口打开媒体",
	"downloadMedia":        "媒体另存为",
	"copyMediaURL":         "复制媒体地址",
}

// zhContextMenuLabelText 兜底：部分平台只给出英文文案（如 Save as）。
var zhContextMenuLabelText = map[string]string{
	"Back":                     "后退",
	"Forward":                  "前进",
	"Refresh":                  "刷新",
	"Reload":                   "刷新",
	"Stop":                     "停止",
	"Save as":                  "另存为",
	"Save As":                  "另存为",
	"Print":                    "打印",
	"Inspect":                  "检查元素",
	"Inspect Element":          "检查元素",
	"Undo":                     "撤销",
	"Redo":                     "重做",
	"Cut":                      "剪切",
	"Copy":                     "复制",
	"Paste":                    "粘贴",
	"Paste and match style":    "粘贴并匹配样式",
	"Delete":                   "删除",
	"Select all":               "全选",
	"Select All":               "全选",
	"Open link":                "打开链接",
	"Open link in new window":  "在新窗口打开链接",
	"Download link":            "下载链接",
	"Copy link address":        "复制链接地址",
	"Open image in new window": "在新窗口打开图像",
	"Save image as":            "图片另存为",
	"Copy image":               "复制图像",
	"Copy image address":       "复制图像地址",
}

// installContextMenuLocalization 仅在中文界面设置下改写 WebView 默认菜单文案，
// 保留菜单项的原有行为。
func installContextMenuLocalization(win *mygo.Window, language func() string) {
	win.Page().OnContextMenu(func(e *mygo.ContextMenuEvent) {
		if language() != "zh" {
			return
		}
		localizeMenuItems(e.Menu.Items())
	})
}

func localizeMenuItems(items []*mygo.MenuItem) {
	for _, item := range items {
		if item.Type != mygo.MenuItemSeparator {
			if label, ok := zhContextMenuLabels[item.ID]; ok {
				item.Label = label
			} else if label, ok := zhContextMenuLabelText[item.Label]; ok {
				item.Label = label
			}
		}
		if len(item.Submenu) > 0 {
			localizeMenuItems(item.Submenu)
		}
	}
}
