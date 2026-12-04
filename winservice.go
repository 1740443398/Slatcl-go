package main

import "github.com/wailsapp/wails/v3/pkg/application"

// WinService 提供自绘标题栏需要的窗口操作。
// PCL 的标题栏是 None 边框，所有窗口行为都得自己接。
type WinService struct{}

// Minimise 最小化主窗口。
func (w *WinService) Minimise() {
	if mainWindow != nil {
		mainWindow.Minimise()
	}
}

// Close 关闭主窗口并退出应用。
func (w *WinService) Close() {
	if mainWindow != nil {
		mainWindow.Close()
	}
	application.Get().Quit()
}

// ToggleMaximise 在最大化与还原之间切换。
func (w *WinService) ToggleMaximise() {
	if mainWindow == nil {
		return
	}
	if mainWindow.IsMaximised() {
		mainWindow.UnMaximise()
		return
	}
	mainWindow.Maximise()
}

// SetTheme 把窗口底色跟着界面主题换。
// frameless 窗口的圆角外侧会露出窗口底色，不跟着换就会在深色下留一圈白边。
func (w *WinService) SetTheme(theme string) {
	if mainWindow == nil {
		return
	}
	c := application.NewRGB(234, 242, 254) // --brush-8 浅色页面底
	if theme == "dark" {
		c = application.NewRGB(15, 22, 32) // --brush-8 深色页面底
	}
	mainWindow.SetBackgroundColour(c)
}

// IsMaximised 返回当前是否最大化，供前端更新按钮图标。
func (w *WinService) IsMaximised() bool {
	if mainWindow == nil {
		return false
	}
	return mainWindow.IsMaximised()
}
