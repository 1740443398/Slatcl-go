package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"slatcl-go/internal/assetbus"
	"slatcl-go/internal/settings"
)

//go:embed all:frontend/dist
var assets embed.FS

// mainWindow 保存主窗口引用，供窗口控制服务调用。
// PCL 的窗口是自绘标题栏，最小化/关闭必须走应用侧，不能依赖系统 chrome。
var mainWindow *application.WebviewWindow

func main() {
	// 配置跟着程序走，便携版拷走整个目录就能带走所有设置
	store := settings.Open(baseDir())

	// 共享内存总线：截图、投影预览、体素数据都从这里出，不进 IPC
	bus := assetbus.New()
	defer bus.Close()

	seedSvc := &SeedMapService{bus: bus}
	skinSvc := &SkinService{store: store, bus: bus}
	translateSvc := &TranslateService{store: store}
	launcherSvc := &LauncherService{store: store}
	settingsSvc := &SettingsService{store: store}
	launchSvc := &LaunchService{store: store}
	downloadSvc := &DownloadService{store: store, bus: bus}
	resourceSvc := &ResourceService{store: store, bus: bus}
	accountSvc := &AccountService{store: store}
	toolboxSvc := &ToolboxService{store: store}
	serverSvc := &ServerService{store: store}
	linkSvc := &LinkService{}
	instanceSvc := &InstanceService{store: store}
	pluginSvc := &PluginService{}

	app := application.New(application.Options{
		Name:        "SLATCL",
		Description: "SLATCL 启动器",
		Services: []application.Service{
			application.NewService(&MotdService{}),
			application.NewService(&LabService{}),
			application.NewService(&WinService{}),
			application.NewService(seedSvc),
			application.NewService(skinSvc),
			application.NewService(translateSvc),
			application.NewService(launcherSvc),
			application.NewService(settingsSvc),
			application.NewService(launchSvc),
			application.NewService(downloadSvc),
			application.NewService(resourceSvc),
			application.NewService(accountSvc),
			application.NewService(toolboxSvc),
			application.NewService(serverSvc),
			application.NewService(linkSvc),
			application.NewService(&Pcl3Service{}),
			application.NewService(&SecurityService{}),
			application.NewService(&CommunityService{}),
			application.NewService(instanceSvc),
			application.NewService(pluginSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// 需要弹文件对话框与发事件的服务，在 app 建好后再把引用递进去。
	// 服务方法是运行期才被调用的，这里赋值不会和数据竞争。
	seedSvc.app = app
	skinSvc.app = app
	translateSvc.app = app
	launcherSvc.app = app
	launchSvc.app = app
	downloadSvc.app = app
	resourceSvc.app = app
	accountSvc.app = app
	toolboxSvc.app = app
	serverSvc.app = app
	pluginSvc.app = app
	linkSvc.app = app

	// 窗口规格对齐 PCL2 原版（FormMain.xaml）：
	//   Width=850 Height=500，MinWidth=810 MinHeight=470
	// 原版是 WindowStyle=None + 自绘边框与圆角（RadiusX/Y=6），
	// 所以这里保持 Frameless，边框与圆角由前端 .frame 负责绘制。
	mainWindow = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "SLATCL",
		Width:            850,
		Height:           500,
		MinWidth:         810,
		MinHeight:        470,
		Frameless:        true,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
		Windows: application.WindowsWindow{
			Theme: application.Light,
		},
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
