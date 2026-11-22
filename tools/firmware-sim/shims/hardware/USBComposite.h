#pragma once

#include <Stream.h>

#include <cstdint>
#include <string>

#include "core/Configuration.h"

namespace vaultkey {

class USBComposite {
  public:
    USBComposite() { cdc_.attach(hostsim::masterFileDescriptor); }
    bool begin(KeyboardLayout) {
        driverStarted_ = true;
        return true;
    }
    void update(uint32_t) {}
    void setKeyboardLayout(KeyboardLayout) {}
    bool driverStarted() const { return driverStarted_; }
    bool mounted() const { return true; }
    bool suspended() const { return false; }
    bool cdcConnected() const { return true; }
    bool hidReady() { return true; }
    Stream& cdc() { return cdc_; }
    bool typeAuthorized(const std::string&, uint16_t) { return true; }
    void cancelTyping() { typing_ = false; }
    bool typing() const { return typing_; }

  private:
    hostsim::PTYStream cdc_;
    bool driverStarted_ = false;
    bool typing_ = false;
};

}  // namespace vaultkey
