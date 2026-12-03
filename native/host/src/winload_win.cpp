#ifdef _WIN32

#include "winload.h"

#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>

namespace winload {

bool available() { return true; }

Module load(const char* path) {
  return reinterpret_cast<Module>(LoadLibraryA(path));
}

void* proc(Module mod, const char* name) {
  if (!mod) return nullptr;
  return reinterpret_cast<void*>(GetProcAddress(reinterpret_cast<HMODULE>(mod), name));
}

void unload(Module mod) {
  if (mod) FreeLibrary(reinterpret_cast<HMODULE>(mod));
}

void* alloc_rw(std::size_t size) {
  return VirtualAlloc(nullptr, size, MEM_COMMIT | MEM_RESERVE, PAGE_READWRITE);
}

void free_rw(void* p, std::size_t) {
  if (p) VirtualFree(p, 0, MEM_RELEASE);
}

}  // namespace winload

#endif
