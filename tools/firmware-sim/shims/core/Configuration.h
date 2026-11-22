#pragma once

#include <cstdint>

namespace vaultkey {

enum class KeyboardLayout : uint8_t {
    EnUS = 0,
    DeDE,
    EsES,
    FrFR,
    ItIT,
    PtPT,
    SvSE,
    DaDK,
    HuHU,
    JaJP,
    PtBR
};

struct DeviceSettings {
    uint16_t idleTimeoutSeconds = 3600;
    int16_t timezoneMinutes = 0;
    uint8_t displayContrast = 0xCF;
    KeyboardLayout keyboardLayout = KeyboardLayout::EnUS;
    uint16_t hidKeystrokeDelayMs = 20;
};

class Configuration {
  public:
    bool begin() { return true; }
    bool save() { return true; }
    bool reset() {
        settings_ = DeviceSettings{};
        return true;
    }
    const DeviceSettings& settings() const { return settings_; }
    DeviceSettings& settings() { return settings_; }

  private:
    DeviceSettings settings_{};
};

}  // namespace vaultkey
