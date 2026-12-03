#pragma once

#include <cstddef>
#include <cstdint>

// Thin LoadLibrary / GetProcAddress / VirtualAlloc facade.
// Windows: real Win32 API.
// Linux: taviso/loadlibrary PE linker (native stdcall DLLs only; not .NET/XLZ).

namespace winload {

using Module = void*;

bool available();  // true when this build can load Win32 PE plugins

Module load(const char* path);
void* proc(Module mod, const char* name);
void unload(Module mod);

// Writable executable-friendly pages for plugin Init name/desc buffers.
void* alloc_rw(std::size_t size);
void free_rw(void* p, std::size_t size);

}  // namespace winload
