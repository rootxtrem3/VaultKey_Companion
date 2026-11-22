#pragma once

#include <cerrno>
#include <cstddef>
#include <cstdint>
#include <sys/ioctl.h>
#include <unistd.h>

class Print {
  public:
    virtual ~Print() = default;
    virtual std::size_t write(uint8_t value) = 0;
    virtual std::size_t write(const uint8_t* data, std::size_t length) {
        std::size_t written = 0;
        while (written < length) {
            if (write(data[written]) != 1) break;
            ++written;
        }
        return written;
    }
};

class Stream : public Print {
  public:
    virtual int available() = 0;
    virtual int read() = 0;
    virtual int peek() { return -1; }
    virtual void flush() {}
};

namespace vaultkey::hostsim {

class PTYStream final : public Stream {
  public:
    using Print::write;

    void attach(int fileDescriptor) { fd_ = fileDescriptor; }

    int available() override {
        if (fd_ < 0) return 0;
        int count = 0;
        return ioctl(fd_, FIONREAD, &count) == 0 && count > 0 ? count : 0;
    }

    int read() override {
        uint8_t value = 0;
        const ssize_t result = ::read(fd_, &value, 1);
        return result == 1 ? value : -1;
    }

    std::size_t write(uint8_t value) override {
        return write(&value, 1);
    }

    std::size_t write(const uint8_t* data, std::size_t length) override {
        std::size_t offset = 0;
        while (offset < length) {
            const ssize_t result = ::write(fd_, data + offset, length - offset);
            if (result > 0) {
                offset += static_cast<std::size_t>(result);
                continue;
            }
            if (result < 0 && errno == EINTR) continue;
            break;
        }
        return offset;
    }

  private:
    int fd_ = -1;
};

inline int masterFileDescriptor = -1;

}  // namespace vaultkey::hostsim
