#if !defined(_WIN32) && defined(CATNIPVAN_USE_LOADLIBRARY)

#include "winload.h"

#include <cstdio>
#include <cstring>
#include <cstdlib>
#include <mutex>
#include <string>
#include <unordered_map>

#include <sys/mman.h>

extern "C" {
#include "winnt_types.h"
#include "pe_linker.h"
#include "ntoskernel.h"
}

namespace winload {
namespace {

struct ImageSlot {
  struct pe_image pe{};
  bool linked = false;
};

std::mutex g_mu;
std::unordered_map<Module, ImageSlot*> g_mods;
std::uintptr_t g_next = 1;

}  // namespace

bool available() { return true; }

Module load(const char* path) {
  if (!path || !*path) return nullptr;
  auto* slot = new ImageSlot();
  std::snprintf(slot->pe.name, sizeof(slot->pe.name), "%s", path);
  if (!pe_load_library(slot->pe.name, &slot->pe.image, &slot->pe.size)) {
    delete slot;
    return nullptr;
  }
  if (link_pe_images(&slot->pe, 1) != 0) {
    pe_unload_library(slot->pe);
    delete slot;
    return nullptr;
  }
  slot->linked = true;
  // Call DllMain(DLL_PROCESS_ATTACH) if present.
  if (slot->pe.entry) {
    slot->pe.entry(slot->pe.image, 1 /* DLL_PROCESS_ATTACH */, nullptr);
  }
  std::lock_guard<std::mutex> lock(g_mu);
  Module handle = reinterpret_cast<Module>(g_next++);
  g_mods[handle] = slot;
  return handle;
}

void* proc(Module mod, const char* name) {
  if (!mod || !name) return nullptr;
  // get_export searches the global export table populated by link_pe_images.
  void* fn = nullptr;
  if (get_export(name, &fn) == -1) {
    // Also try decorated / stdcall aliases commonly used by 易语言 exports.
    std::string alt = name;
    if (get_export(alt.c_str(), &fn) == -1) {
      return nullptr;
    }
  }
  return fn;
}

void unload(Module mod) {
  if (!mod) return;
  ImageSlot* slot = nullptr;
  {
    std::lock_guard<std::mutex> lock(g_mu);
    auto it = g_mods.find(mod);
    if (it == g_mods.end()) return;
    slot = it->second;
    g_mods.erase(it);
  }
  if (slot->pe.entry) {
    slot->pe.entry(slot->pe.image, 0 /* DLL_PROCESS_DETACH */, nullptr);
  }
  if (slot->linked) pe_unload_library(slot->pe);
  delete slot;
}

void* alloc_rw(std::size_t size) {
  void* p = nullptr;
#if defined(__linux__)
  p = mmap(nullptr, size, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
  if (p == MAP_FAILED) return nullptr;
#else
  p = std::malloc(size);
#endif
  if (p) std::memset(p, 0, size);
  return p;
}

void free_rw(void* p, std::size_t size) {
  if (!p) return;
#if defined(__linux__)
  munmap(p, size);
#else
  std::free(p);
#endif
}

}  // namespace winload

#elif !defined(_WIN32)

#include "winload.h"

namespace winload {
bool available() { return false; }
Module load(const char*) { return nullptr; }
void* proc(Module, const char*) { return nullptr; }
void unload(Module) {}
void* alloc_rw(std::size_t) { return nullptr; }
void free_rw(void*, std::size_t) {}
}  // namespace winload

#endif
