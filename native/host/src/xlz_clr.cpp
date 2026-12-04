#include "xlz_clr.h"
#include "abi.h"

#include <cstdint>
#include <cstring>
#include <string>

#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#endif

#ifdef _MSC_VER
#include <mscoree.h>
#import <mscorlib.tlb> raw_interfaces_only \
    high_property_prefixes("_get", "_put", "_putref") \
    rename("ReportEvent", "ReportEventX")
using namespace mscorlib;
#endif

namespace xlzclr {

#ifdef _MSC_VER
static std::string bstr_to_utf8(BSTR b) {
  if (!b) return "";
  int len = SysStringLen(b);
  if (len <= 0) return "";
  int ulen = WideCharToMultiByte(CP_UTF8, 0, b, len, nullptr, 0, nullptr, nullptr);
  std::string out(static_cast<size_t>(ulen), '\0');
  WideCharToMultiByte(CP_UTF8, 0, b, len, out.data(), ulen, nullptr, nullptr);
  return out;
}
#endif

std::string load_plugin(const std::string& plugin_path, const std::string& api_json, const std::string& plugin_key,
                        std::string& err) {
  err.clear();
#ifndef _WIN32
  err = "XLZ engine requires Win32";
  return "";
#else
  // Optional companion built with /clr (see README).
  using XlzBootstrapFn = const char*(__stdcall*)(const char*, const char*, const char*);
  HMODULE shim = LoadLibraryA("xlz_loader.dll");
  if (shim) {
    auto fn = reinterpret_cast<XlzBootstrapFn>(GetProcAddress(shim, "XlzBootstrap"));
    if (fn) {
      const char* meta = fn(plugin_path.c_str(), api_json.c_str(), plugin_key.c_str());
      return meta ? std::string(meta) : "";
    }
  }

#ifdef _MSC_VER
  HRESULT hr = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
  if (FAILED(hr) && hr != RPC_E_CHANGED_MODE) {
    err = "CoInitializeEx failed";
    return "";
  }

  ICorRuntimeHost* host = nullptr;
  hr = CorBindToRuntimeEx(nullptr, L"v4.0.30319", STARTUP_LOADER_OPTIMIZATION_SINGLE_DOMAIN | STARTUP_CONCURRENT_GC,
                          CLSID_CorRuntimeHost, IID_ICorRuntimeHost, reinterpret_cast<void**>(&host));
  if (FAILED(hr) || !host) {
    err = "CorBindToRuntimeEx failed";
    return "";
  }
  host->Start();

  IUnknown* unk = nullptr;
  host->CreateDomain(L"xlz", nullptr, &unk);
  _AppDomainPtr domain(unk);
  if (!domain) {
    err = "CreateDomain failed";
    return "";
  }

  _bstr_t path(plugin_path.c_str());
  _AssemblyPtr asmPtr = domain->Load_2(path);
  if (!asmPtr) {
    err = "Load_2 failed";
    return "";
  }

  _TypePtr type;
  HRESULT ghr = asmPtr->GetType_2(_bstr_t(L"RobotCore.AppRun"), &type);
  if (FAILED(ghr) || !type) {
    err = "RobotCore.AppRun missing";
    return "";
  }

  SAFEARRAYBOUND bounds[1];
  bounds[0].cElements = 2;
  bounds[0].lLbound = 0;
  SAFEARRAY* args = SafeArrayCreate(VT_VARIANT, 1, bounds);
  LONG idx = 0;
  _variant_t a0(api_json.c_str());
  _variant_t a1(plugin_key.c_str());
  SafeArrayPutElement(args, &idx, &a0);
  idx = 1;
  SafeArrayPutElement(args, &idx, &a1);

  _variant_t ret;
  _variant_t empty;
  ghr = type->InvokeMember_3(_bstr_t(L"apprun"), static_cast<BindingFlags>(BindingFlags_Public | BindingFlags_Static),
                            nullptr, empty, args, &ret);
  SafeArrayDestroy(args);
  if (FAILED(ghr)) {
    err = "apprun invoke failed";
    return "";
  }
  if (ret.vt == VT_BSTR) return bstr_to_utf8(ret.bstrVal);
  err = "apprun returned non-string";
  return "";
#else
  err = "XLZ CLR hosting requires MSVC; place xlz_loader.dll beside catnipvan-host.exe";
  return "";
#endif
#endif
}

int call_event(const std::string& meta_json, const char* callback_key, const void* struct_ptr, size_t struct_size) {
  (void)struct_size;
  std::string key = callback_key;
  std::string tok = "\"" + key + "\":";
  size_t pos = meta_json.find(tok);
  if (pos == std::string::npos) return -1;
  pos += tok.size();
  while (pos < meta_json.size() && (meta_json[pos] == ' ' || meta_json[pos] == '\t')) ++pos;
  size_t end = pos;
  while (end < meta_json.size() && meta_json[end] >= '0' && meta_json[end] <= '9') ++end;
  if (end == pos) return -1;
  uintptr_t addr = 0;
  try {
    addr = static_cast<uintptr_t>(std::stoul(meta_json.substr(pos, end - pos)));
  } catch (...) {
    return -1;
  }
  if (addr == 0) return -1;
  using Fn = int(__stdcall*)(const void*);
  auto fn = reinterpret_cast<Fn>(addr);
  return fn(struct_ptr);
}

}  // namespace xlzclr