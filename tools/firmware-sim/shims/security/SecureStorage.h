#pragma once

#include <algorithm>
#include <cstdint>
#include <map>
#include <utility>
#include <vector>

#include "security/Crypto.h"
#include "security/SecureZero.h"
#include "vault/Models.h"

namespace vaultkey {

enum class StorageStatus : uint8_t { NotInitialized, Ready, Locked };

class SecureStorage {
  public:
    bool begin(bool) {
        mounted_ = true;
        status_ = StorageStatus::Ready;
        return true;
    }
    bool unlock(const uint8_t masterKey[Crypto::KEY_SIZE]) {
        if (!mounted_ || masterKey == nullptr) return false;
        unlocked_ = true;
        status_ = StorageStatus::Ready;
        return true;
    }
    void lock() {
        unlocked_ = false;
        status_ = StorageStatus::Locked;
    }
    bool unlocked() const { return unlocked_; }
    bool healthy() const { return status_ == StorageStatus::Ready; }
    const char* statusText() const {
        if (!mounted_) return "not_initialized";
        return unlocked_ ? "ready" : "locked";
    }
    bool writeRecord(RecordType type, uint32_t id,
                     const std::vector<uint8_t>& plaintext) {
        if (!unlocked_ || id == 0) return false;
        records_[{type, id}] = plaintext;
        return true;
    }
    bool readRecord(RecordType type, uint32_t id,
                    std::vector<uint8_t>& plaintext) {
        plaintext.clear();
        if (!unlocked_) return false;
        const auto found = records_.find({type, id});
        if (found == records_.end()) return false;
        plaintext = found->second;
        return true;
    }
    bool deleteRecord(RecordType type, uint32_t id) {
        return unlocked_ && records_.erase({type, id}) == 1;
    }
    std::vector<uint32_t> listIds(RecordType type) const {
        std::vector<uint32_t> ids;
        if (!unlocked_) return ids;
        for (const auto& record : records_) {
            if (record.first.first == type) ids.push_back(record.first.second);
        }
        std::sort(ids.begin(), ids.end());
        return ids;
    }
    bool wipe() {
        for (auto& record : records_) secureClear(record.second);
        records_.clear();
        return true;
    }

  private:
    std::map<std::pair<RecordType, uint32_t>, std::vector<uint8_t>> records_;
    StorageStatus status_ = StorageStatus::NotInitialized;
    bool mounted_ = false;
    bool unlocked_ = false;
};

}  // namespace vaultkey
