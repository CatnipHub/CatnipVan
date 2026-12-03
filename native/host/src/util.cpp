#include "util.h"

#include <algorithm>
#include <chrono>
#include <cstring>
#include <mutex>
#include <vector>

#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#endif

namespace util {

static std::mutex g_retain_mu;
static std::vector<char*> g_retain;
static std::string g_bot_qq = "0";
static std::string g_bot_nick = "CatnipVan";
static bool g_mute_send = false;

void set_bot_qq(const std::string& qq) { g_bot_qq = qq; }
void set_bot_nick(const std::string& nick) { g_bot_nick = nick; }
void set_mute_send(bool mute) { g_mute_send = mute; }
bool mute_send() { return g_mute_send; }
const std::string& bot_qq() { return g_bot_qq; }
const std::string& bot_nick() { return g_bot_nick; }

intptr_t ret_ansi(const std::string& s) {
  std::lock_guard<std::mutex> lk(g_retain_mu);
  size_t n = s.size() + 1;
  char* p = new char[n];
  std::memcpy(p, s.c_str(), n);
  g_retain.push_back(p);
  return reinterpret_cast<intptr_t>(p);
}

std::string ansi_to_utf8(const char* s) {
  if (!s) return "";
#ifdef _WIN32
  if (!*s) return "";
  int wlen = MultiByteToWideChar(CP_ACP, 0, s, -1, nullptr, 0);
  if (wlen <= 0) return std::string(s);
  std::vector<wchar_t> w(static_cast<size_t>(wlen), L'\0');
  MultiByteToWideChar(CP_ACP, 0, s, -1, w.data(), wlen);
  int ulen = WideCharToMultiByte(CP_UTF8, 0, w.c_str(), -1, nullptr, 0, nullptr, nullptr);
  if (ulen <= 0) return std::string(s);
  std::string u(static_cast<size_t>(ulen), '\0');
  WideCharToMultiByte(CP_UTF8, 0, w.c_str(), -1, u.data(), ulen, nullptr, nullptr);
  while (!u.empty() && u.back() == '\0') u.pop_back();
  return u;
#else
  return std::string(s);
#endif
}

std::string utf8_from_ansi(const char* s) { return ansi_to_utf8(s); }

std::string json_escape(const std::string& s) {
  std::string out;
  out.reserve(s.size() + 8);
  for (unsigned char c : s) {
    switch (c) {
      case '\\': out += "\\\\"; break;
      case '"': out += "\\\""; break;
      case '\n': out += "\\n"; break;
      case '\r': out += "\\r"; break;
      case '\t': out += "\\t"; break;
      default:
        if (c < 0x20) out += ' ';
        else out += static_cast<char>(c);
    }
  }
  return out;
}

static const char kB64[] =
    "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";

std::string bytes_b64(const uint8_t* data, int32_t len) {
  if (!data || len <= 0) return "";
  std::string out;
  out.reserve(static_cast<size_t>((len + 2) / 3) * 4);
  int i = 0;
  while (i < len) {
    int remain = len - i;
    uint32_t n = data[i++] << 16;
    if (remain > 1) n |= data[i++] << 8;
    if (remain > 2) n |= data[i++];
    out.push_back(kB64[(n >> 18) & 63]);
    out.push_back(kB64[(n >> 12) & 63]);
    out.push_back(remain > 1 ? kB64[(n >> 6) & 63] : '=');
    out.push_back(remain > 2 ? kB64[n & 63] : '=');
  }
  return out;
}

int64_t now_unix() {
  using namespace std::chrono;
  return duration_cast<seconds>(system_clock::now().time_since_epoch()).count();
}

std::string extract_json_string(const std::string& json, const std::string& key) {
  std::string tok = "\"" + key + "\":";
  size_t i = json.find(tok);
  if (i == std::string::npos) return "";
  i += tok.size();
  while (i < json.size() && (json[i] == ' ' || json[i] == '\t')) ++i;
  if (i >= json.size()) return "";
  if (json[i] == '"') {
  ++i;
  std::string out;
  while (i < json.size()) {
    char c = json[i++];
    if (c == '\\' && i < json.size()) {
      char e = json[i++];
      if (e == 'n') out.push_back('\n');
      else if (e == 'r') out.push_back('\r');
      else if (e == 't') out.push_back('\t');
      else out.push_back(e);
      continue;
    }
    if (c == '"') break;
    out.push_back(c);
  }
  return out;
  }
  size_t s = i;
  while (i < json.size() && json[i] != ',' && json[i] != '}') ++i;
  std::string num = json.substr(s, i - s);
  while (!num.empty() && (num.back() == ' ' || num.back() == '\t')) num.pop_back();
  return num;
}

int64_t extract_json_int(const std::string& json, const std::string& key) {
  std::string v = extract_json_string(json, key);
  if (v.empty()) return 0;
  try {
    return std::stoll(v);
  } catch (...) {
    return 0;
  }
}

intptr_t native_thunk(intptr_t target) {
#ifdef _WIN32
  void* mem = VirtualAlloc(nullptr, 16, MEM_COMMIT | MEM_RESERVE, PAGE_EXECUTE_READWRITE);
  if (!mem) return 0;
  auto* code = static_cast<uint8_t*>(mem);
  code[0] = 0xB8;
  uint32_t addr = static_cast<uint32_t>(target);
  code[1] = static_cast<uint8_t>(addr & 0xFF);
  code[2] = static_cast<uint8_t>((addr >> 8) & 0xFF);
  code[3] = static_cast<uint8_t>((addr >> 16) & 0xFF);
  code[4] = static_cast<uint8_t>((addr >> 24) & 0xFF);
  code[5] = 0xFF;
  code[6] = 0xE0;
  return reinterpret_cast<intptr_t>(mem);
#else
  return target;
#endif
}

}  // namespace util