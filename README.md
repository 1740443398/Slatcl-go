# SLATCL-Go

SLATCL 启动器的 Go / Wails v3 重写版。

以 `new/SLATCL`（VB.NET + WPF）为功能基准，以 PCL2 原版为交互与视觉基准：
**功能只多不少**，页面层级、图标、交互逻辑保持原版一致，界面细节按 PCL2 打磨。

## 技术栈

| 层 | 选型 |
|---|---|
| 桌面壳 | Wails v3（Go 1.26+） |
| 前端 | React + TypeScript + Vite |
| 存储 | 纯 JSON 文件，无数据库、无框架依赖 |
| 网络 | BMCLAPI / Modrinth / CurseForge / Mojang 官方清单 |

## 功能概览

- **启动** —— 正版（微软 OAuth Device Code → Xbox Live → XSTS → Minecraft）与离线登录，
  头像、账号下拉、购买正版、官网入口、下载游戏、版本选择
- **下载** —— 原版游戏、Mod、整合包、数据包、资源包、光影包；Modrinth / CurseForge 双源检索、
  自动补前置、下载量排序、offset 分页
- **加载器安装** —— Forge / NeoForge / Fabric / Fabric API / OptiFine / OptiFabric / LiteLoader
  七张卡片，数据源为 BMCLAPI2 元数据接口
- **联机** —— 联机大厅、远程协助、好友
- **设置** —— 启动 / 联机 / 个性化 / 其他四组，含离线皮肤、11 套预设、16 套主题配色
- **实例** —— 多实例管理、版本图标、Mod 启停、依赖检查、回收站、导出
- **社区** —— 公告、反馈、投票、回声洞
- **开服** —— 一键开服全套流程
- **插件** —— 插件管理
- **更多** —— 帮助、反馈、投票、插件、关于

### 主题系统

对齐 PCL 的 HSL 动态配色引擎，16 套主题（龙猫蓝 / 甜柠青 / 小草绿 / 菠萝黄 / 橡木棕 /
玄素黑 / 滑稽彩 / 铁杆粉 / 神秘紫 / 秋仪金 / 活跃橙 / 跳票红 / 极客蓝 / 欧皇彩 /
自定义 / 小猫绿），切换即时生效，明暗两套亮度自动派生。

## 构建

```bash
./build.sh          # 生产版
./build.sh dev      # 开发版（保留调试信息）
```

构建产物输出到 `go项目工作地/finish/exe/slatcl-go.exe`。

构建参数带 `-H windowsgui`，双击运行**不会出现黑色控制台窗口**。

## 服务端密钥

客户端与服务端之间的共享密钥**不入版本库**。取值优先级：

1. 环境变量 `SLATCL_CLIENT_KEY`
2. 构建期 ldflags 注入（`build.sh` 从 `secrets/client_key.txt` 读取）
3. 本地 `secrets/client_key.txt`

`secrets/` 已在 `.gitignore` 中。密钥缺失时其余功能不受影响，仅社区接口写操作会被服务端拒绝。

## 开发

```bash
cd frontend && npm install && npm run dev   # 前端热更新
wails3 generate bindings .                   # 重新生成 Go ↔ TS 绑定
go test ./internal/...                       # 后端单测
```

## 图标

全部图标取自 PCL2 / SLATCL 原版资源：

- 矢量图标 —— 从 PCL2 的 XAML `Logo/Data` 1024 坐标系与 `ModBase.cs` 的
  FontAwesome 24 坐标常量提取，生成 `frontend/src/pcl-icons.ts`
- 位图图标 —— 从 `new/SLATCL/Images/Blocks/` 复制到 `frontend/public/icons/`

不使用任何手绘近似图标。
