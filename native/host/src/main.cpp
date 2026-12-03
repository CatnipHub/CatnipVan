#include "ipc.h"
#include "mc_engine.h"
#include "util.h"
#include "xlz_engine.h"

#include <iostream>
#include <string>
#include <vector>

static std::string arg_value(const std::vector<std::string>& args, const std::string& key) {
  for (size_t i = 0; i + 1 < args.size(); ++i) {
    if (args[i] == key) return args[i + 1];
  }
  return "";
}

static bool has_flag(const std::vector<std::string>& args, const std::string& key) {
  for (const auto& a : args) {
    if (a == key) return true;
  }
  return false;
}

static void usage() {
  std::cerr << "catnipvan-host --engine mc|xlz --plugin <dll> [--qq N] [--nick S] [--data DIR] [--setting]\n";
}

int main(int argc, char** argv) {
  std::vector<std::string> args;
  for (int i = 1; i < argc; ++i) args.emplace_back(argv[i]);

  std::string engine = arg_value(args, "--engine");
  std::string plugin = arg_value(args, "--plugin");
  if (engine.empty() || plugin.empty()) {
    usage();
    return 2;
  }

  ipc::init_stdio_utf8();

  if (engine == "mc") {
    mc::Options o;
    o.plugin = plugin;
    o.qq = arg_value(args, "--qq");
    o.nick = arg_value(args, "--nick");
    o.setting = has_flag(args, "--setting");
    return mc::run(o);
  }
  if (engine == "xlz") {
    xlz::Options o;
    o.plugin = plugin;
    o.qq = arg_value(args, "--qq");
    o.nick = arg_value(args, "--nick");
    o.data_dir = arg_value(args, "--data");
    return xlz::run(o);
  }

  usage();
  return 2;
}