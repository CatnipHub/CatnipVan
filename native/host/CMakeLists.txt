cmake_minimum_required(VERSION 3.20)
project(catnipvan-host LANGUAGES CXX)

# Win32 / x86 native host for MengC (mc) and XiaoLiZi (xlz) plugins.
# Build on Windows with Visual Studio (v143) and -A Win32:
#   cmake -S native/host -B native/host/build -A Win32
#   cmake --build native/host/build --config Release

if(NOT WIN32)
  message(FATAL_ERROR "CMake path is Windows/MSVC Win32 only. On Linux use: make -f Makefile.linux (taviso/loadlibrary).")
endif()

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

add_executable(catnipvan-host
  src/main.cpp
  src/ipc.cpp
  src/util.cpp
  src/mc_engine.cpp
  src/mc_api.cpp
  src/mc_api_generated.cpp
  src/xlz_engine.cpp
  src/xlz_api.cpp
  src/xlz_clr.cpp
)

target_include_directories(catnipvan-host PRIVATE
  ${CMAKE_CURRENT_SOURCE_DIR}/include
  ${CMAKE_CURRENT_SOURCE_DIR}/src
)

target_compile_definitions(catnipvan-host PRIVATE
  WIN32_LEAN_AND_MEAN
  NOMINMAX
  _CRT_SECURE_NO_WARNINGS
)

target_link_libraries(catnipvan-host PRIVATE
  mscoree
)

if(MSVC)
  target_compile_options(catnipvan-host PRIVATE /W3 /EHsc)
  target_link_options(catnipvan-host PRIVATE /SUBSYSTEM:CONSOLE)
endif()

set_target_properties(catnipvan-host PROPERTIES OUTPUT_NAME "catnipvan-host")