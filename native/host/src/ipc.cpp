#include "ipc.h"

#include "util.h"

#include <atomic>
#include <condition_variable>
#include <cstring>
#include <iostream>
#include <mutex>
#include <unordered_map>

#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <io.h>
#include <fcntl.h>
#include <windows.h>
#endif

namespace ipc {

static std::mutex g_io_mu;
static std::mutex g_wait_mu;
static std::condition_variable g_wait_cv;
static std::unordered_map<std::string, ApiResult> g_pending_results;
static std::atomic<uint64_t> g_seq{1};

void init_stdio_utf8() {
#ifdef _WIN32
  SetConsoleOutputCP(CP_UTF8);
  SetConsoleCP(CP_UTF8);
  _setmode(_fileno(stdout), _O_BINARY);
  _setmode(_fileno(stdin), _O_BINARY);
#endif
  std::ios::sync_with_stdio(false);
}

void emit_line(const std::string& json_utf8) {
  std::lock_guard<std::mutex> lk(g_io_mu);
  std::cout << json_utf8 << '\n';
  std::cout.flush();
}

void emit_error(const std::string& msg) {
  nlohmann::json j{{"type", "error"}, {"msg", msg}};
  emit_line(j.dump());
}

void emit_ready(const std::string& name, const std::string& desc, const std::string& qq) {
  nlohmann::json j{{"type", "ready"}, {"name", name}, {"desc", desc}};
  if (!qq.empty()) j["qq"] = qq;
  emit_line(j.dump());
}

void emit_processed(int ret) {
  nlohmann::json j{{"type", "processed"}, {"ret", ret}};
  emit_line(j.dump());
}

void emit_log(const std::string& msg_utf8) {
  nlohmann::json j{{"type", "log"}, {"msg", msg_utf8}};
  emit_line(j.dump());
}

static std::string next_id() {
  return "req" + std::to_string(g_seq.fetch_add(1));
}

static bool wait_bool(const std::string& id, int timeout_ms) {
  std::unique_lock<std::mutex> lk(g_wait_mu);
  if (!g_wait_cv.wait_for(lk, std::chrono::milliseconds(timeout_ms), [&] {
        return g_pending_results.find(id) != g_pending_results.end();
      })) {
    return false;
  }
  auto it = g_pending_results.find(id);
  bool ok = it->second.ok && it->second.bool_val;
  g_pending_results.erase(it);
  return ok;
}

void deliver_api_result(const nlohmann::json& obj) {
  std::string id = obj.value("id", "");
  if (id.empty()) return;
  ApiResult r;
  r.ok = obj.value("ok", false);
  r.bool_val = obj.value("bool", false);
  r.int_val = obj.value("int", 0);
  r.int64_val = obj.value("int64", static_cast<int64_t>(0));
  r.str_val = obj.value("str", "");
  r.err = obj.value("error", "");
  if (obj.contains("value") && obj["value"].is_string()) r.str_val = obj["value"].get<std::string>();
  {
    std::lock_guard<std::mutex> lk(g_wait_mu);
    g_pending_results[id] = r;
  }
  g_wait_cv.notify_all();
}

ApiResult api_call(const std::string& api_name, const nlohmann::json& params, int timeout_ms) {
  std::string id = next_id();
  nlohmann::json j{{"type", "api_call"}, {"api", api_name}, {"id", id}, {"params", params}};
  emit_line(j.dump());
  std::unique_lock<std::mutex> lk(g_wait_mu);
  if (!g_wait_cv.wait_for(lk, std::chrono::milliseconds(timeout_ms), [&] {
        return g_pending_results.find(id) != g_pending_results.end();
      })) {
    ApiResult r;
    r.ok = false;
    r.err = "timeout";
    return r;
  }
  ApiResult r = g_pending_results[id];
  g_pending_results.erase(id);
  return r;
}

bool emit_send_group(int64_t group, const char* msg, int64_t) {
  std::string id = next_id();
  nlohmann::json j{{"type", "send_group"}, {"group", group}, {"msg", util::ansi_to_utf8(msg ? msg : "")}, {"id", id}};
  emit_line(j.dump());
  return wait_bool(id, 30000);
}

bool emit_send_private(int64_t user, const char* msg) {
  std::string id = next_id();
  nlohmann::json j{{"type", "send_private"}, {"user", user}, {"msg", util::ansi_to_utf8(msg ? msg : "")}, {"id", id}};
  emit_line(j.dump());
  return wait_bool(id, 30000);
}

bool emit_send_temp(int64_t group, int64_t user, const char* msg) {
  std::string id = next_id();
  nlohmann::json j{
      {"type", "send_temp"}, {"group", group}, {"user", user}, {"msg", util::ansi_to_utf8(msg ? msg : "")}, {"id", id}};
  emit_line(j.dump());
  return wait_bool(id, 30000);
}

}  // namespace ipc