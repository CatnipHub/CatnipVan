#pragma once

#include <cstdint>
#include <string>

#include <nlohmann/json.hpp>

namespace ipc {

struct ApiResult {
  bool ok = false;
  std::string str_val;
  bool bool_val = false;
  int32_t int_val = 0;
  int64_t int64_val = 0;
  std::string err;
};

void init_stdio_utf8();
void emit_line(const std::string& json_utf8);
void emit_error(const std::string& msg);
void emit_ready(const std::string& name, const std::string& desc, const std::string& qq = "");
void emit_processed(int ret);
void emit_log(const std::string& msg_utf8);

bool emit_send_group(int64_t group, const char* msg, int64_t other);
bool emit_send_private(int64_t user, const char* msg);
bool emit_send_temp(int64_t group, int64_t user, const char* msg);

// Synchronous call to Go bridge; returns honest failure if unsupported or timeout.
ApiResult api_call(const std::string& api_name, const nlohmann::json& params, int timeout_ms = 30000);

// Invoked from main read loop when stdin delivers api_result.
void deliver_api_result(const nlohmann::json& obj);

}  // namespace ipc