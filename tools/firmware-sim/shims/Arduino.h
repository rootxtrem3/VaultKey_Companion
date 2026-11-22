#pragma once

#include <chrono>
#include <cstdint>

namespace vaultkey::hostsim {

inline uint32_t loopMillis = 0;

inline void refreshMillis() {
    static const auto started = std::chrono::steady_clock::now();
    const auto elapsed = std::chrono::steady_clock::now() - started;
    loopMillis = static_cast<uint32_t>(
        std::chrono::duration_cast<std::chrono::milliseconds>(elapsed).count());
}

}  // namespace vaultkey::hostsim

// Keep time fixed throughout one Application::update() call. The firmware
// snapshots now before processing CDC and compares it after command handling;
// allowing millis() to advance inside that call can make now-lastActivity
// underflow and trigger an immediate idle lock.
inline uint32_t millis() { return vaultkey::hostsim::loopMillis; }

inline void enableLoopWDT() {}

class ESPClass {
  public:
    void restart() {}
};

inline ESPClass ESP;
