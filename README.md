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

另开终端启动桌面端：

```bash
cd desktop
npm install
npm run dev
```

示例配置只启用 sandbox（`127.0.0.1:7799`），不连任何平台也能在模拟器里试词库与事件。Desktop 经 `tcp://127.0.0.1:17888` 连守护进程（也可用 Windows Named Pipe，见配置说明）。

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
