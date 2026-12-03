#include "mc_engine.h"

#include "ipc.h"
#include "mc_api.h"
#include "util.h"
#include "abi.h"
#include "winload.h"

#include <nlohmann/json.hpp>
#include <cstring>
#include <iostream>
#include <string>

namespace mc {

using json = nlohmann::json;

#if defined(_WIN32) || defined(CATNIPVAN_USE_LOADLIBRARY)
using FnInit = void(CATNIPVAN_STDCALL*)(void* pName, void* pDesc, const char* apidata);
using FnVoid = void(CATNIPVAN_STDCALL*)();
using FnGroupMsg = int(CATNIPVAN_STDCALL*)(int64_t, int64_t, int64_t, int64_t, int64_t, int, int, const char*, const char*,
                                        const char*, const char*);
using FnFriendMsg = int(CATNIPVAN_STDCALL*)(int64_t, int64_t, int64_t, int64_t, int64_t, int, int, int, int, const char*,
                                         const char*, const char*);
#endif

static bool parse_incoming(const std::string& line, bool* is_private, json& payload) {
  try {
    payload = json::parse(line);
  } catch (...) {
    return false;
  }
  if (payload.contains("cmd")) {
    std::string cmd = payload.value("cmd", "");
    if (cmd == "exit") return false;
    *is_private = (cmd == "private");
    return true;
  }
  std::string type = payload.value("type", "");
  if (type == "exit" || payload.contains("exit")) return false;
  if (type == "friend_msg" || type == "private_msg") {
    *is_private = true;
    return true;
  }
  if (type == "group_msg") {
    *is_private = false;
    return true;
  }
  if (type == "api_result") {
    ipc::deliver_api_result(payload);
    return true;
  }
  if (line.find("\"private\"") != std::string::npos) {
    *is_private = true;
    return true;
  }
  *is_private = false;
  return true;
}

static int64_t jlong(const json& o, const char* key, int64_t def = 0) {
  if (!o.contains(key)) return def;
  if (o[key].is_number_integer()) return o[key].get<int64_t>();
  if (o[key].is_string()) {
    try {
      return std::stoll(o[key].get<std::string>());
    } catch (...) {
      return def;
    }
  }
  return def;
}

static std::string jstr(const json& o, const char* key) {
  if (!o.contains(key)) return "";
  if (o[key].is_string()) return o[key].get<std::string>();
  if (o[key].is_number()) return std::to_string(o[key].get<int64_t>());
  return "";
}

int run(const Options& opts) {
#if !defined(_WIN32) && !defined(CATNIPVAN_USE_LOADLIBRARY)
  ipc::emit_error("MC engine: this build has no PE loader (need Windows or Linux+taviso/loadlibrary)");
  return 10;
#else
  if (!winload::available()) {
    ipc::emit_error("MC engine: PE loader unavailable");
    return 10;
  }

  util::set_bot_qq(opts.qq.empty() ? "0" : opts.qq);
  util::set_bot_nick(opts.nick.empty() ? "CatnipVan" : opts.nick);

  std::string table = mcapi::build_api_table_json();
  void* nameBuf = winload::alloc_rw(512);
  void* descBuf = winload::alloc_rw(1024);
  if (!nameBuf || !descBuf) {
    ipc::emit_error("alloc_rw 失败");
    return 3;
  }

  winload::Module h = winload::load(opts.plugin.c_str());
  if (!h) {
    ipc::emit_error("LoadLibrary/pe_load 失败（Linux 需 Win32 stdcall 原生 DLL；.NET/XLZ 不可用）");
    winload::free_rw(nameBuf, 512);
    winload::free_rw(descBuf, 1024);
    return 3;
  }

  auto pInit = reinterpret_cast<FnInit>(winload::proc(h, "Init"));
  if (!pInit) {
    ipc::emit_error("无 Init 导出");
    winload::unload(h);
    winload::free_rw(nameBuf, 512);
    winload::free_rw(descBuf, 1024);
    return 4;
  }
  pInit(nameBuf, descBuf, table.c_str());
  char nb[256]{}, db[512]{};
  std::memcpy(nb, nameBuf, sizeof(nb) - 1);
  std::memcpy(db, descBuf, sizeof(db) - 1);
  std::string pname(nb);
  std::string pdesc(db);
  auto trim0 = [](std::string& s) {
    auto z = s.find('\0');
    if (z != std::string::npos) s.resize(z);
  };
  trim0(pname);
  trim0(pdesc);

  if (opts.setting) {
#ifndef _WIN32
    ipc::emit_error("Linux loadlibrary 路径不支持 --setting GUI");
    winload::unload(h);
    winload::free_rw(nameBuf, 512);
    winload::free_rw(descBuf, 1024);
    return 5;
#else
    auto pSetting = reinterpret_cast<FnVoid>(winload::proc(h, "Setting"));
    if (!pSetting) {
      ipc::emit_error("插件没有 Setting 导出");
      return 5;
    }
    util::set_mute_send(true);
    if (auto pEn = reinterpret_cast<FnVoid>(winload::proc(h, "Enable"))) {
      pEn();
    }
    pSetting();
    if (auto pDis = reinterpret_cast<FnVoid>(winload::proc(h, "Disable"))) pDis();
    if (auto pUn = reinterpret_cast<FnVoid>(winload::proc(h, "Uninit"))) pUn();
    winload::unload(h);
    winload::free_rw(nameBuf, 512);
    winload::free_rw(descBuf, 1024);
    return 0;
#endif
  }

  if (auto pEnable = reinterpret_cast<FnVoid>(winload::proc(h, "Enable"))) pEnable();
  ipc::emit_ready(pname, pdesc, util::bot_qq());

  auto pG = reinterpret_cast<FnGroupMsg>(winload::proc(h, "onGroupMsg"));
  auto pF = reinterpret_cast<FnFriendMsg>(winload::proc(h, "onFriendMsg"));

  std::string line;
  int64_t seq = 1000;
  while (std::getline(std::cin, line)) {
    line.erase(0, line.find_first_not_of(" \t\r\n"));
    if (line.empty()) continue;
    bool is_private = false;
    json payload;
    if (!parse_incoming(line, &is_private, payload)) break;
    if (payload.value("type", "") == "api_result") continue;

    std::string msg = jstr(payload, "msg");
    if (msg.empty()) msg = util::extract_json_string(line, "msg");
    int64_t grp = jlong(payload, "group");
    int64_t usr = jlong(payload, "user");
    int64_t rnd = jlong(payload, "random");
    std::string nick2 = jstr(payload, "card");
    if (grp == 0) grp = util::extract_json_int(line, "group");
    if (usr == 0) usr = util::extract_json_int(line, "user");
    if (rnd == 0) rnd = util::extract_json_int(line, "random");
    ++seq;
    if (rnd == 0) rnd = seq;
    int64_t botqq = 0;
    try {
      botqq = std::stoll(util::bot_qq());
    } catch (...) {
      botqq = 0;
    }
    int ret = -1;
    if (is_private) {
      if (pF)
        ret = pF(botqq, usr, 0, util::now_unix(), seq, 166, 0, 0, static_cast<int>(seq),
                 nick2.empty() ? "用户" : nick2.c_str(), "", msg.c_str());
    } else if (pG) {
      std::string gname = jstr(payload, "groupname");
      if (gname.empty()) gname = "群" + std::to_string(grp);
      ret = pG(botqq, grp, usr, rnd, util::now_unix(), static_cast<int>(seq), 0,
               nick2.empty() ? "用户" : nick2.c_str(), "", gname.c_str(), msg.c_str());
    }
    ipc::emit_processed(ret);
  }

  if (auto pDis = reinterpret_cast<FnVoid>(winload::proc(h, "Disable"))) pDis();
  if (auto pUn = reinterpret_cast<FnVoid>(winload::proc(h, "Uninit"))) pUn();
  winload::unload(h);
  winload::free_rw(nameBuf, 512);
  winload::free_rw(descBuf, 1024);
  return 0;
#endif
}

}  // namespace mc
