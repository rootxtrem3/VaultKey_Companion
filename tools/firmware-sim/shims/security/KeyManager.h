#pragma once

#include <algorithm>
#include <cctype>
#include <cstdint>
#include <cstring>
#include <string>

#include "security/Crypto.h"
#include "security/SecureZero.h"

namespace vaultkey {

class KeyManager {
  public:
    bool begin() { return true; }
    bool envelopePresent() const { return provisioned_; }
    bool provisioned() const { return provisioned_; }
    bool create(const std::string& pin, SecureBytes<Crypto::KEY_SIZE>& masterKey) {
        if (provisioned_ || !validPin(pin) ||
            !Crypto::randomBytes(masterKey.data(), masterKey.size())) {
            return false;
        }
        pin_ = pin;
        std::memcpy(key_, masterKey.data(), sizeof(key_));
        masterKey.markValid();
        provisioned_ = true;
        return true;
    }
    bool unlock(const std::string& pin, SecureBytes<Crypto::KEY_SIZE>& masterKey) {
        if (!provisioned_ || pin != pin_) return false;
        std::memcpy(masterKey.data(), key_, sizeof(key_));
        masterKey.markValid();
        return true;
    }
    bool changePin(const uint8_t masterKey[Crypto::KEY_SIZE],
                   const std::string& newPin) {
        if (!validPin(newPin) ||
            !Crypto::constantTimeEqual(masterKey, key_, sizeof(key_))) {
            return false;
        }
        pin_ = newPin;
        return true;
    }
    bool markFactoryResetPending() {
        resetPending_ = true;
        return true;
    }
    bool factoryResetPending() const { return resetPending_; }
    bool destroy() {
        secureZero(key_, sizeof(key_));
        secureClear(pin_);
        provisioned_ = false;
        resetPending_ = false;
        failures_ = 0;
        retryAfter_ = 0;
        return true;
    }
    uint16_t failedAttempts() const { return failures_; }
    uint64_t retryAfterUnix() const { return retryAfter_; }
    bool setRetryState(uint16_t failures, uint64_t retryAfterUnix) {
        failures_ = failures;
        retryAfter_ = retryAfterUnix;
        return true;
    }
    bool clearRetryState() {
        failures_ = 0;
        retryAfter_ = 0;
        return true;
    }
    static bool validPin(const std::string& pin) {
        return pin.size() == 6 &&
               std::all_of(pin.begin(), pin.end(),
                           [](char value) { return std::isdigit(static_cast<unsigned char>(value)); });
    }

  private:
    uint8_t key_[Crypto::KEY_SIZE]{};
    std::string pin_;
    uint16_t failures_ = 0;
    uint64_t retryAfter_ = 0;
    bool provisioned_ = false;
    bool resetPending_ = false;
};

}  // namespace vaultkey
