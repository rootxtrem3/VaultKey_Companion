#pragma once

#include <Wire.h>

#include <cstdint>

namespace vaultkey {

class Display {
  public:
    bool begin(TwoWire&) {
        ready_ = true;
        return true;
    }
    bool ready() const { return ready_; }
    void setContrast(uint8_t) {}
    void showBoot(const char* = "Initializing...") {}
    void showError(const char*, const char*) {}

  private:
    bool ready_ = false;
};

}  // namespace vaultkey
