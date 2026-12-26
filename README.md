# SnapRec

一款基于 **Go + Wails** 开发的轻量级、跨平台桌面**区域截屏与录屏工具**。

* **极致小巧**：Windows 单文件绿色 `.exe` 仅约 **12 MB**，双击即用，无需安装 FFmpeg 或 Python 环境。
* **现代高效**：Go 负责底层抓屏、剪贴板、系统托盘、全局快捷键和录屏边框；前端 WebView 负责流畅的交互界面、标注绘制以及 WebCodecs H.264 硬件编码封装 MP4。
* **多语言可扩展**：内置简体中文与英文，支持通过新增 JSON 语言包零代码扩展更多语言。

## 界面预览

<table>
  <tr>
    <td align="center"><img src="docs/images/home.png" alt="主界面" width="380" /><br /><sub>主界面</sub></td>
    <td align="center"><img src="docs/images/settings.png" alt="设置页面" width="380" /><br /><sub>设置页面</sub></td>
  </tr>
</table>

---

## 一、核心功能

1. **区域截屏 & 标注**
   * 拖动鼠标框选任意区域，自动适配高 DPI 缩放屏幕。
   * **选框（矩形）**：默认粗细 `4px`，支持切换颜色与粗细。
   * **锥形箭头**：尾部细、箭头粗的实心箭头，默认粗细 `7px`。
   * **文字标注**：点击画布输入文字，支持**拖动移动位置**、**拖动右下角手柄或点击 `A-` / `A+` 放大缩小**、**双击重新编辑**、**修改颜色**（默认红色 `#ef4444`）。
   * **快捷导出**：支持 **复制**（原生剪贴板，可直接粘贴到微信/QQ/文档）、**保存**（PNG）以及 **复制并保存**。
2. **区域录屏（直接输出 MP4）**
   * 框选任意区域后，会在选区外侧自动显示**置顶、鼠标穿透的红色边框**，清晰标识录制范围且不会被录进视频。
   * 窗口自动缩小为**置顶悬浮控制条**，支持实时计时、**暂停 / 继续**、**停止并保存**。
   * 内置 WebCodecs H.264 + `mp4-muxer` 直接输出标准 `.mp4` 文件（不依赖外部 FFmpeg）。
3. **全局快捷键 & 系统托盘**
   * 默认全局快捷键：Windows 下为 **`Alt+1`**（区域截屏）、**`Alt+2`**（区域录屏）；macOS 下为 **`Cmd+1`**（区域截屏）、**`Cmd+2`**（区域录屏），后台驻留托盘时随时可用。
   * 关闭窗口默认最小化到右下角系统托盘；左键/双击托盘图标恢复主界面，右键菜单支持 **区域截屏、区域录屏、设置、打开主界面、退出**。
4. **设置与持久化**
   * 支持切换界面语言、自定义默认保存文件夹、自定义截屏/录屏全局快捷键、开关**开机自动启动**、开关关闭最小化到托盘、调整录屏帧率（15/24/30 FPS）与画质。
   * 配置文件自动保存在用户配置目录（Windows 下位于 `%AppData%\SnapRec\config.json`）。

---

## 二、软件使用说明

### 1. 启动
直接双击 `build/bin/SnapRec.exe` 即可运行，无需安装。

### 2. 区域截屏操作
1. 点击主界面 **「区域截屏」**、右键托盘菜单，或按全局快捷键（Windows **`Alt+1`** / macOS **`Cmd+1`**）。
2. 按住鼠标左键拖动框选目标区域（按 `ESC` 可取消）。
3. 在下方工具栏选择标注工具：
   * **选框 / 箭头**：在选区内拖动绘制；可切换颜色与线条粗细。
   * **文字**：在选区内点击输入文字，`Enter` 确认，`Shift+Enter` 换行；已放置的文字可**直接拖动改位置**、**拖右下角手柄或按 `A-`/`A+` 调大小**、**双击重新编辑**、选中后按 `Delete` 删除。
   * **撤销 / 清空**：点击撤销按钮或按 `Ctrl+Z`。
4. 点击 **「复制」**、**「保存」** 或 **「复制并保存」** 完成截屏。

### 3. 区域录屏操作
1. 点击主界面 **「区域录屏」**、右键托盘菜单，或按全局快捷键（Windows **`Alt+2`** / macOS **`Cmd+2`**）。
2. 拖动框选要录制的区域，确认无误后点击 **「开始录制」**（如需重新框选可点 **「重选」**）。
3. 开始录制后，屏幕上会出现**红框**标识录制范围，并弹出置顶控制条：
   * 点击 **「暂停 / 继续」** 控制录制节奏；
   * 点击 **「停止并保存」** 自动封装为 `.mp4` 保存到你设置的保存目录。

### 4. 设置与多语言扩展
* 点击右上角 **「设置」** 可修改语言、保存路径、快捷键、开机自启和录屏参数，所有改动即时生效并自动保存。
* **新增其他语言**：只需在 `frontend/src/i18n/locales/` 目录下新增一个 JSON 文件（如 `ja-JP.json`，参照 `zh-CN.json` 结构并在 `_meta` 中填写 `code` 和 `name`），重新打包后程序会自动识别并显示在语言列表中。

---

## 三、如何自己开发与打包

### 1. 环境准备

打包本项目只需要安装以下工具（**Windows 下不需要安装 Visual Studio C++ Build Tools**）：

1. **Go**（1.24 及以上）：https://go.dev/dl/
2. **Node.js**（18 及以上，含 npm）：https://nodejs.org/
3. **Wails CLI v2**：安装好 Go 后，在终端执行：

```powershell
# 国内网络建议配置 Go 代理加速
go env -w GOPROXY=https://proxy.golang.org,https://goproxy.cn,direct

# 安装 Wails v2 CLI
go install github.com/wailsapp/wails/v2/cmd/wails@latest

# 验证安装成功
wails version
```

> 提示：请确保 `%USERPROFILE%\go\bin` 已加入系统环境变量 `PATH`。

---

### 2. 项目目录结构

```text
snap-rec/
├── main.go                             # Wails 应用入口与窗口配置
├── app.go                              # Go 后端核心（抓屏、WebSocket 帧流、保存文件、配置接口）
├── config.go                           # 配置读写与持久化
├── wails.json                          # Wails 构建配置
├── internal/
│   └── platform/                       # 按操作系统隔离的原生能力模块
│       ├── types.go                    # 统一平台接口与托盘图标嵌入
│       ├── assets/trayicon.png         # 系统托盘 / macOS 菜单栏图标
│       ├── platform_windows.go         # Windows：托盘、全局快捷键、开机自启、红框、CF_DIB 剪贴板
│       ├── platform_darwin.go          # macOS：菜单栏托盘、Carbon 快捷键、LaunchAgent 自启、红框、NSPasteboard
│       └── platform_linux.go           # Linux：预留扩展接口（后续按需补充）
├── build/
│   ├── appicon.png                     # 应用图标源文件（打包时自动生成 .ico / .icns）
│   └── bin/                            # 打包产物输出目录（SnapRec.exe / SnapRec.app）
└── frontend/
    ├── package.json                    # 前端依赖（Vite + mp4-muxer）
    └── src/
        ├── main.js                     # 主界面、设置页、事件绑定
        ├── annotator.js                # 截屏选区与选框/箭头/文字标注
        ├── recorder.js                 # WebCodecs H.264 编码与 MP4 封装
        ├── styles.css                  # 界面样式
        ├── assets/logo.png             # 界面左上角 Logo
        └── i18n/
            ├── index.js                # 语言包自动发现与切换
            └── locales/                # zh-CN.json、en-US.json 等语言包
```

---

### 3. 本地开发调试

在项目根目录执行：

```powershell
# 首次运行先安装前端依赖
cd frontend
npm install
cd ..

# 启动热重载开发模式
wails dev
```

---

### 4. 自己打包单文件程序

#### Windows（产出单文件 `.exe`）

在项目根目录执行：

```powershell
# 构建前端
cd frontend
npm run build
cd ..

# 打包 Windows 单文件可执行程序
wails build -clean
```

打包完成后，单文件可执行程序位于：
`build/bin/SnapRec.exe`

> **可选进一步压缩体积**：如果电脑安装了 [UPX](https://upx.github.io/)，可以执行 `wails build -clean -upx` 将 `.exe` 从 ~12 MB 压到约 4~5 MB（注意：UPX 压缩后的程序偶尔可能被部分杀毒软件误报）。

#### macOS / Linux 打包

Wails 支持在对应系统上直接构建原生应用：

* **macOS**（在 Mac 上运行，需安装 Xcode Command Line Tools，已完整支持菜单栏托盘、全局快捷键、开机自启、录屏红框与剪贴板）：
  ```bash
  wails build -clean
  ```
  产物位于 `build/bin/SnapRec.app`。（首次使用截屏/录屏时，在 `系统设置 → 隐私与安全性 → 屏幕录制` 中勾选 `SnapRec` 即可。）
* **Linux**（在 Linux 上运行，需安装 `libgtk-3-dev`、`libwebkit2gtk-4.0-dev` 或 `4.1`）：
  ```bash
  wails build -clean
  ```
  产物位于 `build/bin/SnapRec`。

#### 没有 Mac 电脑？用 GitHub Actions 云端自动打 Mac + Win 双端包

项目已内置 `.github/workflows/build.yml`：
1. 将本项目推送到你的 GitHub 仓库。
2. 打开仓库的 **Actions** → 选择 **Build SnapRec (Windows & macOS)** → 点击 **Run workflow**（或推送形如 `v1.0.0` 的 Git Tag 自动触发并发布 Release）。
3. 等待约 2~3 分钟，在构建结果的 **Artifacts**（或 Release 页面）中即可直接下载：
   * `SnapRec-macos-universal.zip`（内含 `SnapRec.app`，M 系列芯片与 Intel Mac 通用）
   * `SnapRec-windows-amd64.exe`（Windows 单文件）
4. **未签名 Mac 应用首次打开提示**：若 macOS 提示“无法验证开发者”或“已损坏”，在 Mac 终端执行：
   ```bash
   xattr -cr /Applications/SnapRec.app
   ```
   然后在 `系统设置 → 隐私与安全性 → 屏幕录制` 中勾选 `SnapRec` 即可正常使用。

---

### 5. 如何更换应用图标

1. 替换以下三个图标文件：
   * `build/appicon.png`（程序文件、任务栏与窗口图标）
   * `internal/platform/assets/trayicon.png`（系统托盘 / macOS 菜单栏图标，建议 64×64 PNG）
   * `frontend/src/assets/logo.png`（软件主界面左上角 Logo）
2. 删除旧缓存图标 `build/windows/icon.ico`（如果存在）。
3. 重新执行 `wails build -clean` 即可生成带新图标的 `SnapRec.exe`。
