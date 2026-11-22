#pragma once

#include <cstdint>

namespace vaultkey {

class Application;
class Display;
class Buttons;

class UIManager {
  public:
    UIManager(Application&, Display&, Buttons&) {}
    void begin() {}
    void update(uint32_t) {}
    void forceLocked() {}
};

}  // namespace vaultkey
