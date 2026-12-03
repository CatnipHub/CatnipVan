#include "xlz_engine.h"

#include "ipc.h"
#include "util.h"
#include "xlz_api.h"
#include "xlz_clr.h"

#include <nlohmann/json.hpp>
#include <algorithm>
#include <filesystem>
#include <iostream>
#include <string>

#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#endif

namespace xlz {

#pragma pack(push, 1)
struct PrivateEvent {
  int64_t SenderQQ;
  int64_t ThisQQ;
  uint32_t MessageReq;
  int64_t MessageSeq;
  uint32_t MessageReceiveTime;
  int64_t MessageGroupQQ;
  uint32_t MessageSendTime;
  int64_t MessageRandom;
  uint32_t MessageClip;
  uint32_t MessageClipCount;
  int64_t MessageClipID;
  intptr_t MessageContent;
  uint32_t BubbleID;
  int32_t MessageType;
  int32_t MessageSubType;
  int32_t MessageSubTemporaryType;
  uint32_t RedEnvelopeType;
  intptr_t SessionToken;
  int64_t SourceEventQQ;
  intptr_t SourceEventQQName;
  intptr_t FileID;
  intptr_t FileMD5;
  intptr_t FileName;
  int64_t MsgGroupId;
};

struct GroupEvent {
  int64_t SenderQQ;
  int64_t ThisQQ;
  int32_t MessageReq;
  int32_t MessageReceiveTime;
  int64_t MessageGroupQQ;
  intptr_t SourceGroupName;
  intptr_t SenderNickname;
  int32_t MessageSendTime;
  int64_t MessageRandom;
  int32_t MessageClip;
  int32_t MessageClipCount;
  int64_t MessageClipID;
  int32_t MessageType;
  intptr_t SenderTitle;
  intptr_t MessageContent;
  intptr_t ReplyMessageContent;
  int32_t BubbleID;
  int32_t GroupChatLevel;
  int32_t PendantID;
  intptr_t AnonymousNickname;
  intptr_t AnonymousFalg;
  intptr_t ReservedParameters;
  int64_t AnonymousId;
  int32_t FontId;
};
#pragma pack(pop)

using json = nlohmann::json;

static int64_t jlon(const json& o, const char* k, int64_t d = 0) {
  if (!o.contains(k)) return d;
  if (o[k].is_number_integer()) return o[k].get<int64_t>();
  if (o[k].is_string()) {
    try {
      return std::stoll(o[k].get<std::string>());
    } catch (...) {
      return d;
    }
  }
  return d;
}

static std::string jstr(const json& o, const char* k) {
  if (!o.contains(k)) return "";
  if (o[k].is_string()) return o[k].get<std::string>();
  return o[k].dump();
}

int run(const Options& opts) {
#ifndef _WIN32
  ipc::emit_error("XLZ engine requires Windows CLR hosting; taviso/loadlibrary cannot run .NET XLZ plugins");
  return 10;
#else
  xlzapi::HostState st;
  st.plugin_key = "xlz:" + (opts.qq.empty() ? "0" : opts.qq);
  st.data_dir = opts.data_dir;
  if (st.data_dir.empty()) {
    wchar_t buf[MAX_PATH];
    GetTempPathW(MAX_PATH, buf);
    char tmp[MAX_PATH];
    WideCharToMultiByte(CP_UTF8, 0, buf, -1, tmp, MAX_PATH, nullptr, nullptr);
    st.data_dir = std::string(tmp) + "xlz-" + (opts.qq.empty() ? "0" : opts.qq);
  }
  std::error_code ec;
  std::filesystem::create_directories(st.data_dir, ec);
  SetCurrentDirectoryA(st.data_dir.c_str());

  try {
    st.this_qq = std::stoll(opts.qq);
  } catch (...) {
    st.this_qq = 0;
  }
  util::set_bot_qq(opts.qq.empty() ? "0" : opts.qq);
  util::set_bot_nick(opts.nick.empty() ? "CatnipVan" : opts.nick);
  xlzapi::set_state(&st);

  std::string api_json = xlzapi::build_api_table_json();
  std::string err;
  std::string meta = xlzclr::load_plugin(opts.plugin, api_json, st.plugin_key, err);
  if (meta.empty() || meta.find("groupmsaddres") == std::string::npos) {
    ipc::emit_log(err.empty() ? "XLZ 插件加载失败" : err);
    ipc::emit_error("XLZ plugin load failed");
    return 5;
  }
  st.last_meta = meta;
  xlzapi::set_state(&st);

  std::string name = util::extract_json_string(meta, "appname");
  std::string author = util::extract_json_string(meta, "author");
  std::string ver = util::extract_json_string(meta, "appv");
  std::string desc = author;
  if (!ver.empty()) desc = desc.empty() ? ver : desc + " / " + ver;
  ipc::emit_ready(name, desc, util::bot_qq());
  xlzclr::call_event(meta, "useproaddres", nullptr, 0);

  std::string line;
  while (std::getline(std::cin, line)) {
    line.erase(0, line.find_first_not_of(" \t\r\n"));
    if (line.empty()) continue;
    json obj;
    try {
      obj = json::parse(line);
    } catch (...) {
      continue;
    }
    if (obj.value("type", "") == "api_result") {
      ipc::deliver_api_result(obj);
      continue;
    }
    std::string cmd = obj.value("cmd", "");
    std::string type = obj.value("type", "");
    if (cmd == "exit" || type == "exit" || obj.contains("exit")) break;
    bool is_group = (cmd == "group" || type == "group_msg");
    bool is_private = (cmd == "private" || type == "friend_msg" || type == "private_msg");
    if (!is_group && !is_private) continue;

    std::string msg = jstr(obj, "msg");
    if (is_private) {
      intptr_t pMsg = util::ret_ansi(msg);
      PrivateEvent e{};
      e.SenderQQ = jlon(obj, "user");
      e.ThisQQ = st.this_qq;
      e.MessageReq = static_cast<uint32_t>(jlon(obj, "req"));
      e.MessageSeq = jlon(obj, "seq");
      e.MessageReceiveTime = static_cast<uint32_t>(util::now_unix());
      e.MessageGroupQQ = jlon(obj, "group");
      e.MessageSendTime = static_cast<uint32_t>(util::now_unix());
      e.MessageRandom = jlon(obj, "random");
      e.MessageClip = 1;
      e.MessageClipCount = 1;
      e.MessageContent = pMsg;
      e.MessageType = static_cast<int32_t>(jlon(obj, "mtype", 166));
      e.MessageSubType = static_cast<int32_t>(jlon(obj, "msub"));
      e.MessageSubTemporaryType = static_cast<int32_t>(jlon(obj, "mtemp"));
      e.MsgGroupId = jlon(obj, "group");
      xlzclr::call_event(meta, "friendmsaddres", &e, sizeof(e));
    } else {
      intptr_t pMsg = util::ret_ansi(msg);
      std::string card = jstr(obj, "card");
      std::string gname = jstr(obj, "groupname");
      intptr_t pCard = util::ret_ansi(card);
      intptr_t pGname = util::ret_ansi(gname.empty() ? ("群" + std::to_string(jlon(obj, "group"))) : gname);
      GroupEvent e{};
      e.SenderQQ = jlon(obj, "user");
      e.ThisQQ = st.this_qq;
      e.MessageReq = static_cast<int32_t>(jlon(obj, "req"));
      e.MessageReceiveTime = static_cast<int32_t>(util::now_unix());
      e.MessageGroupQQ = jlon(obj, "group");
      e.SourceGroupName = pGname;
      e.SenderNickname = pCard;
      e.MessageSendTime = static_cast<int32_t>(util::now_unix());
      e.MessageRandom = jlon(obj, "random");
      e.MessageClip = 1;
      e.MessageClipCount = 1;
      e.MessageType = static_cast<int32_t>(jlon(obj, "mtype", 134));
      e.MessageContent = pMsg;
      xlzclr::call_event(meta, "groupmsaddres", &e, sizeof(e));
    }
    ipc::emit_processed(0);
  }

  xlzclr::call_event(meta, "banproaddres", nullptr, 0);
  return 0;
#endif
}

}  // namespace xlz