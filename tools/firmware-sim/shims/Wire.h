#pragma once

#include <cstdint>

class TwoWire {
  public:
    bool begin(int, int, uint32_t) { return true; }
    void setClock(uint32_t) {}
};

inline TwoWire Wire;
