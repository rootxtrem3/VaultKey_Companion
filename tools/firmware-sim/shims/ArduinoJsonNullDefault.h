#pragma once

// ArduinoJson 7's generic operator| template binds std::nullptr_t more closely
// than its const-char overload. The firmware currently uses
// `variant | nullptr` for cmd and id, which therefore returns nullptr even for
// valid JSON strings. Keep the firmware checkout untouched and provide the
// intended overload only for this host build. Remove this shim once the
// firmware uses `.as<const char*>()` or a typed `(const char*)nullptr` default.

#include <cstddef>
#include <ArduinoJson.h>

ARDUINOJSON_BEGIN_PUBLIC_NAMESPACE

inline const char* operator|(const JsonVariantConst& variant, std::nullptr_t) {
    return variant.is<const char*>() ? variant.as<const char*>() : nullptr;
}

ARDUINOJSON_END_PUBLIC_NAMESPACE
