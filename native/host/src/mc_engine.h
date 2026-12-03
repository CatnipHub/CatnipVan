#pragma once

#include <string>

namespace mc {

struct Options {
  std::string plugin;
  std::string qq;
  std::string nick;
  bool setting = false;
};

int run(const Options& opts);

}  // namespace mc