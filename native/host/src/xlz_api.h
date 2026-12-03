#pragma once

#include <cstdint>
#include <string>
#include <vector>

namespace xlzapi {

struct HostState {
  std::string plugin_key;
  std::string data_dir;
  int64_t this_qq = 0;
  std::string last_meta;
  std::vector<intptr_t> thunks;
};

void set_state(HostState* state);
HostState* state();

std::string build_api_table_json();

}  // namespace xlzapi