# catnipvan-host

Native process that loads legacy QQ plugin DLLs and speaks newline-delimited UTF-8 JSON on stdin/stdout with CatnipVan (`internal/hostbridge`).

## Engines

| `--engine` | Plugin type | Windows | Linux (`taviso/loadlibrary`) |
|------------|-------------|---------|------------------------------|
| `mc` | MengC / 萌尘 (stdcall exports `Init`, `onGroupMsg`, …) | `LoadLibrary` | PE linker via [taviso/loadlibrary](https://github.com/taviso/loadlibrary) |
| `xlz` | XiaoLiZi / 小栗子 (.NET `RobotCore.AppRun.apprun`) | CLR hosting | **Not supported** (needs CLR; loadlibrary is for native PE only) |

## CLI

```text
catnipvan-host --engine mc|xlz --plugin <path/to/plugin.dll> [--qq N] [--nick S] [--data DIR] [--setting]
```

- **`--setting`** (MC, Windows only): plugin settings UI; send APIs muted.
- **`--data`** (XLZ): plugin working directory.

## Build

### Windows (MSVC Win32)

```powershell
powershell -File native/host/build.ps1
```

Output: `native/host/build/Release/catnipvan-host.exe` (or `out/`).

### Linux (32-bit ELF + loadlibrary)

Requires a **32-bit toolchain** (MC plugins are Win32):

```bash
# Debian/Ubuntu
sudo apt-get install gcc-multilib g++-multilib libc6-dev-i386

cd native/host
make -f Makefile.linux
# → out/catnipvan-host
```

Vendored PE loader lives in `third_party/loadlibrary/` (GPL-2.0-or-later; see `NOTICE`).

Limitations on Linux:

- Only **native stdcall** Win32 DLLs (typical MengC / 易语言 `DllExport` plugins).
- Plugins that need a full Win32 GUI, COM, or undocumented kernel APIs may fail until the corresponding stubs are added under `peloader/winapi/`.
- **XLZ .NET plugins will not load.**

## MC API 表生成

`src/mc_api_generated.cpp` 由 `tools/gen_mc_api.py` 根据 `tools/ApiTable.g.cs`（MengCRobot 委托签名）生成，请勿手改：

```bash
python3 tools/gen_mc_api.py
```

封送规则与 C# 委托一致（x86 stdcall）：`long`→`int64_t`（栈上 8 字节）、`bool`→`int32_t`（BOOL）、`string`→`const char*`（ANSI）、`byte[]`→`const uint8_t*` + 紧随的长度参数、`ref T`→`void*`。

- 发消息类 API 走 `send_group` / `send_private` / `send_temp`，其余经 `api_call` 交给 Go 桥；Go 侧未实现的 API 会如实返回失败（空串 / 0 / false）。
- 带 `ref` 输出参数的 API（列表、结构体）目前**不写出参**并返回失败，避免在未知结构布局下写坏插件内存；需要在 Go 侧定义结果结构后再补。

## IPC (stdio)

**Host → CatnipVan (stdout)**

- `{"type":"ready","name":"…","desc":"…","qq":"…"}`
- `{"type":"send_group","group":123,"msg":"…","id":"reqN"}`
- `{"type":"send_private","user":123,"msg":"…","id":"reqN"}`
- `{"type":"send_temp","group":…,"user":…,"msg":…,"id":"reqN"}`
- `{"type":"log","msg":"…"}`
- `{"type":"api_call","api":"禁言群成员","id":"reqN","params":{…}}`
- `{"type":"processed","ret":0}`

**CatnipVan → Host (stdin)**

- `{"type":"group_msg",…}` / `{"type":"friend_msg",…}`
- `{"type":"api_result","id":"reqN","ok":true,…}`
- `{"type":"exit"}`

Send / mute / kick / recall wait for `api_result` and return failure when `ok` is false.

`取框架QQ` returns the bot QQ string (not the data directory).

## Config

```json
"host": {
  "enable": true,
  "binary": "catnipvan-host",
  "pluginDir": "plugins/native"
}
```

On Linux, `hostbridge` resolves `catnipvan-host` / `native/host/out/catnipvan-host`. On Windows it also accepts `catnipvan-host.exe`.
