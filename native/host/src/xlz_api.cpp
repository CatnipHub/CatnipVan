#include "xlz_api.h"

#include "abi.h"
#include "ipc.h"
#include "util.h"

#include <nlohmann/json.hpp>

namespace xlzapi {

static HostState* g_state = nullptr;

void set_state(HostState* state) { g_state = state; }
HostState* state() { return g_state; }

static intptr_t __stdcall xl_log(const char* pkey, const char* msg, int, int) {
  (void)pkey;
  ipc::emit_log(util::ansi_to_utf8(msg ? msg : ""));
  return util::ret_ansi("0");
}

static intptr_t __stdcall xl_send_private(const char* pkey, int64_t self, int64_t user, const char* content, int64_t*,
                                        uint32_t*) {
  (void)pkey;
  (void)self;
  if (util::mute_send()) return util::ret_ansi("0");
  bool ok = ipc::emit_send_private(user, content);
  return util::ret_ansi(ok ? "0" : "");
}

static intptr_t __stdcall xl_send_group(const char* pkey, int64_t self, int64_t group, const char* content, bool) {
  (void)pkey;
  (void)self;
  if (util::mute_send()) return util::ret_ansi("0");
  bool ok = ipc::emit_send_group(group, content, 0);
  return util::ret_ansi(ok ? "0" : "");
}

static intptr_t __stdcall xl_send_temp(const char* pkey, int64_t self, int64_t group, int64_t user, const char* content,
                                       int64_t*, int*) {
  (void)pkey;
  (void)self;
  if (util::mute_send()) return util::ret_ansi("0");
  bool ok = ipc::emit_send_temp(group, user, content);
  return util::ret_ansi(ok ? "0" : "");
}

static intptr_t __stdcall xl_data_dir(const char* pkey) {
  (void)pkey;
  if (!g_state) return util::ret_ansi("");
  return util::ret_ansi(g_state->data_dir);
}

// Fixed: 取框架QQ returns QQ string, not data directory.
static intptr_t __stdcall xl_bot_qq(const char* pkey) {
  (void)pkey;
  return util::ret_ansi(util::bot_qq());
}

static intptr_t __stdcall xl_name_cache(const char* pkey, int64_t) {
  (void)pkey;
  return util::ret_ansi("");
}

static intptr_t __stdcall xl_name_force(const char* pkey, int64_t, const char*) {
  (void)pkey;
  return util::ret_ansi("");
}

static intptr_t __stdcall xl_group_nick(const char* pkey, int64_t, int64_t, int64_t) {
  (void)pkey;
  return util::ret_ansi("");
}

std::string build_api_table_json() {
  using json = nlohmann::json;
  json j = json::object();
  auto add = [&](const char* name, intptr_t fn) {
    intptr_t th = util::native_thunk(fn);
    if (g_state && th) g_state->thunks.push_back(th);
    j[name] = th ? static_cast<int>(th) : static_cast<int>(fn);
  };
  add("输出日志", reinterpret_cast<intptr_t>(&xl_log));
  add("发送好友消息", reinterpret_cast<intptr_t>(&xl_send_private));
  add("发送群消息", reinterpret_cast<intptr_t>(&xl_send_group));
  add("发送群临时消息", reinterpret_cast<intptr_t>(&xl_send_temp));
  add("取插件数据目录", reinterpret_cast<intptr_t>(&xl_data_dir));
  add("取框架QQ", reinterpret_cast<intptr_t>(&xl_bot_qq));
  add("取昵称_从缓存", reinterpret_cast<intptr_t>(&xl_name_cache));
  add("取群名称_从缓存", reinterpret_cast<intptr_t>(&xl_name_cache));
  add("强制取昵称", reinterpret_cast<intptr_t>(&xl_name_force));
  add("取群名片", reinterpret_cast<intptr_t>(&xl_group_nick));
  return j.dump();
}

}  // namespace xlzapi