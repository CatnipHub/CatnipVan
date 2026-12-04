<div align="center">

![LOGO](http://bot.ziyi.asia/VanBot_logo.png)

</div>

# CatnipVan

> **说明：** 本仓库是 [VanBot](https://github.com/Van-Zone/VanBot) 生态的 **分支实现**，主项目与权威文档仍以 [https://github.com/Van-Zone/VanBot](https://github.com/Van-Zone/VanBot) 为准。  
> **特别感谢** [Van-Zone/VanBot](https://github.com/Van-Zone/VanBot) 及 [VanBot.Core](https://github.com/Van-Zone/VanBot.Core)、[VanBot.Adapter](https://github.com/Van-Zone/VanBot.Adapter)、[VanBot.Plugin](https://github.com/Van-Zone/VanBot.Plugin)、[mc-host](https://github.com/Van-Zone/mc-host)、[xlz-host](https://github.com/Van-Zone/xlz-host)、[txt-lexicon](https://github.com/Van-Zone/txt-lexicon) 的全部开发者。

多平台机器人方案。业务代码只面对统一的事件、消息段和会话能力，各平台的协议差异由适配器承担。

相对主线 VanBot（Node.js 多仓），本分支把内核、适配器、keyword、txt 词库收成 **单一 Go 守护进程** `catnipvand`，桌面端改为 **Electron**（无内嵌 WebUI），萌尘 / 小栗子宿主合并为 `catnipvan-host`（Windows 完整；Linux 仅原生 MC DLL，经 [taviso/loadlibrary](https://github.com/taviso/loadlibrary)）。

与主线仓库的对应关系：

| 主线仓库 | 内容 | 本分支落点 |
| --- | --- | --- |
| [VanBot](https://github.com/Van-Zone/VanBot) | 总体说明、市场清单、问题分流 | 本 README、`configs/market/` |
| [VanBot.Core](https://github.com/Van-Zone/VanBot.Core) | 框架内核、控制台、桌面端 | `cmd/catnipvand`、`internal/*`、`desktop/` |
| [VanBot.Adapter](https://github.com/Van-Zone/VanBot.Adapter) | 公开协议适配器，11 个平台 | `internal/adapter/*`（内置） |
| [VanBot.Plugin](https://github.com/Van-Zone/VanBot.Plugin) | 官方插件（keyword） | `internal/plugin/keyword` |
| [mc-host](https://github.com/Van-Zone/mc-host) / [xlz-host](https://github.com/Van-Zone/xlz-host) | 萌尘 / 小栗子宿主 | `native/host`（合并为 `catnipvan-host`） |
| [txt-lexicon](https://github.com/Van-Zone/txt-lexicon) | 手机 txt 词库引擎 | `internal/plugin/txtlex` |

工具类宿主仍不依赖框架也能单独理解；运行时需要的第三方插件与运行库自备，授权条件自行确认。

## 快速开始

```bash
git clone https://github.com/CatnipHub/CatnipVan.git
cd CatnipVan
cp configs/config.example.json config.json
go run ./cmd/catnipvand -config config.json
```

另开终端启动桌面端（桌面端会自动连接 `tcp://127.0.0.1:17888`；找得到 `catnipvand` 时也可由它代为启动 / 停止 / 重启）：

```bash
cd desktop
npm install
npm run build
npx electron .
```

示例配置只启用 sandbox（`127.0.0.1:7799`），不连任何平台也能在模拟器里试词库与事件。

## 桌面端功能

桌面端覆盖主线 WebUI 与 Windows 桌面壳的全部功能；与主线不同的是不加载外部 TS/JS 插件，原先的「开发」页对应为文本词库工坊。

| 页面 | 内容 |
| --- | --- |
| 概览 | 运行时长 / CPU / 内存、机器人在线环图、近 24 小时收发统计、实时消息流、健康警告 |
| 消息 | 收发消息列表（机器人 / 方向 / 关键词过滤）、消息段查看、原始数据 |
| 日志 | 级别与关键词过滤、暂停、自动滚动、导出、复制、完整内容；日志中的二维码字符画可单独查看 |
| 机器人 | 按适配器内置表单（必填 / 范围 / 格式校验、高级项、密钥遮罩）或 JSON 编辑；添加 / 删除 / 启停 / 发送测试消息 |
| 插件 | 内置插件开关、原生宿主会话与重载、已安装的词库 / 原生插件 |
| 市场 | 插件 / 适配器清单、详情、安装 / 更新 / 移除、风险扫描与确认、源地址设置 |
| 工坊 | txt 词库编辑、模板、静态检查与大纲跳转、风险确认保存、历史备份还原；AI 生成（校验失败自动反馈重试，不自动保存） |
| 沙盒 | 内嵌沙盒聊天页：群聊 / 私聊、图片 / 语音 / 视频 / 文件、撤回、按钮回调 |
| 关键词 | 词库表格（精确 / 模糊、回收站）、标签、数据、定时任务（增 / 删） |
| 设置 | 守护进程 PID / 运行时长 / 输出与启停重启、主题、开机自启、托盘、更新检查、框架与配置路径、AI 配置、配置文件编辑、许可证 |

首次启动需阅读并同意使用说明与 AGPL-3.0；AI 密钥只保存在本机配置，界面始终以 `********` 显示。

需要原生宿主时：

```powershell
# Windows（MC + XLZ）
powershell -ExecutionPolicy Bypass -File native/host/build.ps1
```

```bash
# Linux（仅 MC / 原生 stdcall DLL，需 gcc-multilib）
sudo apt-get install gcc-multilib g++-multilib libc6-dev-i386
make -C native/host -f Makefile.linux
```

然后在 `config.json` 打开 `host.enable`，`binary` 指向 `catnipvan-host`。清单示例见 `plugins/native/manifest.example.json`。

## 市场清单

`configs/market/` 下是两份静态清单，格式与主线 `market/` 一致，供本分支或兼容客户端指向本地 / raw 地址使用：

```json
{
  "adapterApi": "https://raw.githubusercontent.com/CatnipHub/CatnipVan/main/configs/market/adapters.json",
  "pluginApi": "https://raw.githubusercontent.com/CatnipHub/CatnipVan/main/configs/market/plugins.json"
}
```

主线默认清单仍以 [VanBot/market](https://github.com/Van-Zone/VanBot/tree/main/market) 为准。本分支清单当前可为空；留空即关闭在线安装，框架不会去任何默认地址找东西。说明见 [configs/market/README.md](configs/market/README.md)。

## 问题反馈

| 问题 | 提到哪里 |
| --- | --- |
| 主线设计、生态分流、官方文档 | [VanBot/issues](https://github.com/Van-Zone/VanBot/issues) 及对应子仓 |
| 本分支启动失败、Go 内核、Electron、宿主 | [CatnipVan/issues](https://github.com/CatnipHub/CatnipVan/issues) |
| 某个平台协议行为 | 可先对照 [VanBot.Adapter](https://github.com/Van-Zone/VanBot.Adapter)，再在本仓复现 |

提之前先看日志：`data/logs/`（及守护进程 stdout）里的报错比「用不了」有用得多。

## 不包含什么

读取本机聊天客户端数据库、抓取登录凭证、逆向私有协议这一类适配器不在开源范围。它们依赖特定客户端版本、需要在本机抓凭证，分发和长期维护都不适合公开。框架不依赖它们，接口对所有平台一视同仁。

另：本分支不加载外部 JS/TS 插件；keyword / txtlex 为内置 Go 实现。Linux 宿主不支持 XLZ（.NET）；macOS 不提供原生宿主。

## 社区

- 主线文档站：http://bot.ziyi.asia
- 主线 QQ 群：1019070322

## 许可

AGPL-3.0，见 [LICENSE](LICENSE)。  
Linux PE 加载器还包含 [taviso/loadlibrary](https://github.com/taviso/loadlibrary)（GPL-2.0-or-later），见 `native/host/third_party/loadlibrary/NOTICE`。
