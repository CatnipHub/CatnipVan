#pragma once

#include <string>

namespace xlz {

struct Options {
  std::string plugin;
  std::string qq;
  std::string nick;
  std::string data_dir;
};

int run(const Options& opts);

}  // namespace xlz