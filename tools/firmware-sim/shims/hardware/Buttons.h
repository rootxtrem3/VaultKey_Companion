#pragma once

#include <cstdint>

namespace vaultkey {

class Buttons {
  public:
    void begin() {}
    void update(uint32_t) {}
    uint32_t droppedEvents() const { return 0; }
};

}  // namespace vaultkey
