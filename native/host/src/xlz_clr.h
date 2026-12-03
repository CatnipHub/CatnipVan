#pragma once

#include <string>

namespace xlzclr {

// Load a .NET XiaoLiZi plugin and invoke RobotCore.AppRun.apprun(apiJson, pluginKey).
// Returns plugin metadata JSON (with groupmsaddres / friendmsaddres pointers) or empty on failure.
std::string load_plugin(const std::string& plugin_path, const std::string& api_json, const std::string& plugin_key,
                        std::string& err);

// Invoke a callback at address from metadata with struct payload.
int call_event(const std::string& meta_json, const char* callback_key, const void* struct_ptr, size_t struct_size);

}  // namespace xlzclr