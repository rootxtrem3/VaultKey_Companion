#pragma once

namespace vaultkey {

enum class LEDPattern { Startup, Normal, Unlock, AuthFailure, Warning, Error, Wipe };

class LED {
  public:
    void begin() {}
    bool available() const { return false; }
    void set(LEDPattern) {}
    void update() {}
};

}  // namespace vaultkey
