#pragma once

#include <Arduino.h>
#include <Wire.h>

#include <cstdint>
#include <ctime>

#include "core/TimeUtils.h"

namespace vaultkey {

enum class RTCStatus : uint8_t { NotInitialized, Ready };

class RTC {
  public:
    bool begin(TwoWire&) {
        baseUnix_ = static_cast<uint64_t>(std::time(nullptr));
        baseMillis_ = millis();
        ready_ = true;
        return true;
    }
    void update(uint32_t) {}
    bool now(uint64_t& unixTime) const {
        if (!ready_) return false;
        unixTime = baseUnix_ + static_cast<uint32_t>(millis() - baseMillis_) / 1000U;
        return true;
    }
    bool setUnix(uint64_t unixTime) {
        CalendarTime calendar;
        if (!TimeUtils::fromUnix(unixTime, calendar) || calendar.year < 2000 ||
            calendar.year > 2099) {
            return false;
        }
        baseUnix_ = unixTime;
        baseMillis_ = millis();
        ready_ = true;
        return true;
    }
    bool valid() const { return ready_; }
    bool present() const { return true; }
    const char* statusText() const { return ready_ ? "ready" : "not_initialized"; }

  private:
    uint64_t baseUnix_ = 0;
    uint32_t baseMillis_ = 0;
    bool ready_ = false;
};

}  // namespace vaultkey
