#pragma once

#include <cstdint>
#include <string>
#include <vector>

namespace util {

void set_bot_qq(const std::string& qq);
void set_bot_nick(const std::string& nick);
void set_mute_send(bool mute);
bool mute_send();
const std::string& bot_qq();
const std::string& bot_nick();

// Retained ANSI buffers returned to plugins (stdcall).
intptr_t ret_ansi(const std::string& s);
std::string ansi_to_utf8(const char* s);
std::string utf8_from_ansi(const char* s);
std::string json_escape(const std::string& s);

std::string bytes_b64(const uint8_t* data, int32_t len);

int64_t now_unix();

std::string extract_json_string(const std::string& json, const std::string& key);
int64_t extract_json_int(const std::string& json, const std::string& key);

// x86 stdcall thunk: mov eax, imm32; jmp eax
intptr_t native_thunk(intptr_t target);

}  // namespace util