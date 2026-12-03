#pragma once

// Calling-convention helpers for Win32 plugins on Windows and Linux(-m32).
#if defined(_WIN32)
#define CATNIPVAN_STDCALL __stdcall
#else
#if defined(__i386__) || defined(__i386) || defined(_M_IX86)
#define CATNIPVAN_STDCALL __attribute__((stdcall))
#else
// Non-x86 Linux host cannot call Win32 stdcall plugins correctly.
#define CATNIPVAN_STDCALL
#endif
#endif

#ifndef __stdcall
#define __stdcall CATNIPVAN_STDCALL
#endif
