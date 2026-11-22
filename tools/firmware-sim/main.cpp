#include <fcntl.h>
#include <signal.h>
#include <sys/stat.h>
#include <termios.h>
#include <unistd.h>

#include <atomic>
#include <chrono>
#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <iostream>
#include <string>
#include <thread>
#include <vector>

#include <Stream.h>

#include "core/Application.h"

namespace {

std::atomic<bool> running{true};

void stop(int) { running.store(false); }

std::string base32(const std::vector<uint8_t>& input) {
    static constexpr char alphabet[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
    std::string output;
    uint32_t buffer = 0;
    unsigned bits = 0;
    for (uint8_t value : input) {
        buffer = (buffer << 8U) | value;
        bits += 8;
        while (bits >= 5) {
            bits -= 5;
            output.push_back(alphabet[(buffer >> bits) & 0x1FU]);
        }
    }
    if (bits != 0) output.push_back(alphabet[(buffer << (5U - bits)) & 0x1FU]);
    return output;
}

const char* algorithmName(vaultkey::HashAlgorithm algorithm) {
    switch (algorithm) {
        case vaultkey::HashAlgorithm::Sha256: return "SHA256";
        case vaultkey::HashAlgorithm::Sha512: return "SHA512";
        default: return "SHA1";
    }
}

class HostApplication final : public vaultkey::Application {
  public:
    bool handleUSBCommand(const char* command, JsonObjectConst request,
                          JsonObject response,
                          const char*& errorCode) override {
        if (std::strcmp(command, "SIM_GET_CREDENTIAL") == 0) {
            return simulatorCredential(request, response, errorCode);
        }
        if (std::strcmp(command, "SIM_GET_TOTP") == 0) {
            return simulatorTotp(request, response, errorCode);
        }
        return Application::handleUSBCommand(command, request, response,
                                             errorCode);
    }

  private:
    bool requireSimulatorAccess(const char*& errorCode) {
        if (!authentication().unlocked()) {
            errorCode = "device_locked";
            return false;
        }
        if (!provisioningAuthorized()) {
            errorCode = "provisioning_not_authorized";
            return false;
        }
        noteActivity();
        return true;
    }

    bool simulatorCredential(JsonObjectConst request, JsonObject response,
                             const char*& errorCode) {
        if (!requireSimulatorAccess(errorCode)) return false;
        const uint32_t id = request["entry_id"].as<uint32_t>();
        vaultkey::Credential record;
        if (id == 0 || !credentials().get(id, record)) {
            errorCode = "entry_not_found";
            return false;
        }
        response["entry_id"] = record.id;
        response["service"] = record.service;
        response["username"] = record.username;
        response["password"] = record.password;
        response["url"] = record.url;
        response["notes"] = record.notes;
        response["created_at"] = record.createdAt;
        record.clearSensitive();
        return true;
    }

    bool simulatorTotp(JsonObjectConst request, JsonObject response,
                       const char*& errorCode) {
        if (!requireSimulatorAccess(errorCode)) return false;
        const uint32_t id = request["entry_id"].as<uint32_t>();
        vaultkey::TotpEntry entry;
        if (id == 0 || !otp().get(id, entry)) {
            errorCode = "entry_not_found";
            return false;
        }
        uint64_t unixTime = 0;
        std::string code;
        uint16_t remaining = 0;
        if (!rtc().now(unixTime) || !otp().code(id, unixTime, code, remaining)) {
            entry.clearSensitive();
            errorCode = "rtc_time_invalid";
            return false;
        }
        std::string encodedSecret = base32(entry.secret);
        response["entry_id"] = entry.id;
        response["issuer"] = entry.issuer;
        response["account"] = entry.account;
        response["secret"] = encodedSecret;
        response["algorithm"] = algorithmName(entry.algorithm);
        response["digits"] = entry.digits;
        response["period"] = entry.period;
        response["created_at"] = entry.createdAt;
        response["code"] = code;
        response["remaining"] = remaining;
        response["unix"] = unixTime;
        vaultkey::secureClear(encodedSecret);
        vaultkey::secureClear(code);
        entry.clearSensitive();
        return true;
    }
};

struct PTY {
    int master = -1;
    int slave = -1;
    std::string path;
};

bool openPty(PTY& pty, std::string& error) {
    pty.master = posix_openpt(O_RDWR | O_NOCTTY);
    if (pty.master < 0) {
        error = std::string("posix_openpt: ") + std::strerror(errno);
        return false;
    }
    if (grantpt(pty.master) != 0 || unlockpt(pty.master) != 0) {
        error = std::string("prepare pty: ") + std::strerror(errno);
        return false;
    }
    char* slaveName = ptsname(pty.master);
    if (slaveName == nullptr) {
        error = std::string("ptsname: ") + std::strerror(errno);
        return false;
    }
    pty.path = slaveName;
    pty.slave = open(pty.path.c_str(), O_RDWR | O_NOCTTY);
    if (pty.slave < 0) {
        error = std::string("open slave pty: ") + std::strerror(errno);
        return false;
    }
    termios attributes{};
    if (tcgetattr(pty.slave, &attributes) != 0) {
        error = std::string("tcgetattr: ") + std::strerror(errno);
        return false;
    }
    cfmakeraw(&attributes);
    if (tcsetattr(pty.slave, TCSANOW, &attributes) != 0) {
        error = std::string("tcsetattr: ") + std::strerror(errno);
        return false;
    }
    return true;
}

bool installLink(const std::string& link, const std::string& target,
                 std::string& error) {
    if (link.empty()) return true;
    struct stat info{};
    if (lstat(link.c_str(), &info) == 0) {
        if (!S_ISLNK(info.st_mode)) {
            error = "refusing to replace non-symlink at " + link;
            return false;
        }
        if (unlink(link.c_str()) != 0) {
            error = std::string("remove old simulator link: ") +
                    std::strerror(errno);
            return false;
        }
    } else if (errno != ENOENT) {
        error = std::string("inspect simulator link: ") + std::strerror(errno);
        return false;
    }
    const std::size_t slash = link.find_last_of('/');
    if (slash != std::string::npos) {
        const std::string directory = link.substr(0, slash);
        if (!directory.empty() && mkdir(directory.c_str(), 0700) != 0 &&
            errno != EEXIST) {
            error = std::string("create simulator directory: ") +
                    std::strerror(errno);
            return false;
        }
    }
    if (symlink(target.c_str(), link.c_str()) != 0) {
        error = std::string("create simulator link: ") + std::strerror(errno);
        return false;
    }
    return true;
}

bool seed(vaultkey::Application& application) {
    if (!application.setupPin("123456", "123456")) return false;

    uint64_t createdAt = 0;
    (void)application.rtc().now(createdAt);

    vaultkey::Credential first;
    first.service = "GitHub";
    first.username = "octocat";
    first.password = "simulated-password-1";
    first.url = "https://github.test";
    first.notes = "firmware simulator seed";
    first.createdAt = createdAt;
    if (!application.credentials().add(first)) return false;
    first.clearSensitive();

    vaultkey::Credential second;
    second.service = "Example Mail";
    second.username = "user@example.test";
    second.password = "simulated-password-2";
    second.url = "https://mail.example.test";
    second.notes = "firmware simulator seed";
    second.createdAt = createdAt;
    if (!application.credentials().add(second)) return false;
    second.clearSensitive();

    vaultkey::Credential third;
    third.service = "Home Router";
    third.username = "admin";
    third.password = "simulated-password-3";
    third.url = "http://192.0.2.1";
    third.notes = "firmware simulator seed";
    third.createdAt = createdAt;
    if (!application.credentials().add(third)) return false;
    third.clearSensitive();

    uint32_t id = 0;
    std::string parseError;
    if (!application.otp().importUri(
            "otpauth://totp/Example%3Auser%40example.test?secret="
            "JBSWY3DPEHPK3PXP&issuer=Example&algorithm=SHA1&digits=6&period=30",
            createdAt, id, parseError)) {
        std::cerr << "could not seed TOTP: " << parseError << '\n';
        return false;
    }
    if (!application.otp().importUri(
            "otpauth://totp/GitHub%3Aoctocat?secret="
            "JBSWY3DPEHPK3PXP&issuer=GitHub&algorithm=SHA256&digits=8&period=30",
            createdAt, id, parseError)) {
        std::cerr << "could not seed TOTP: " << parseError << '\n';
        return false;
    }
    return application.authorizeProvisioning();
}

}  // namespace

int main(int argc, char** argv) {
    std::string link;
    for (int index = 1; index < argc; ++index) {
        if (std::strcmp(argv[index], "--link") == 0 && index + 1 < argc) {
            link = argv[++index];
            continue;
        }
        if (std::strcmp(argv[index], "--help") == 0) {
            std::cout << "usage: vaultkey-firmware-sim [--link PATH]\n";
            return 0;
        }
        std::cerr << "unknown argument: " << argv[index] << '\n';
        return 2;
    }

    PTY pty;
    std::string error;
    if (!openPty(pty, error)) {
        std::cerr << error << '\n';
        return 1;
    }
    if (!installLink(link, pty.path, error)) {
        std::cerr << error << '\n';
        return 1;
    }

    vaultkey::hostsim::masterFileDescriptor = pty.master;
	vaultkey::hostsim::refreshMillis();
    HostApplication application;
    application.begin();
    if (application.fatal() || !seed(application)) {
        std::cerr << "firmware host initialization failed";
        if (application.fatal()) std::cerr << ": " << application.fatalCode();
        std::cerr << '\n';
        if (!link.empty()) (void)unlink(link.c_str());
        return 1;
    }

    signal(SIGINT, stop);
    signal(SIGTERM, stop);
    const std::string exposedPort = link.empty() ? pty.path : link;
    std::cout << "PORT=" << exposedPort << '\n';
    std::cout << "MODE=firmware-backed-host-simulation\n";
    std::cout.flush();

    while (running.load()) {
		vaultkey::hostsim::refreshMillis();
        application.update();
        std::this_thread::sleep_for(std::chrono::milliseconds(2));
    }

    application.revokeProvisioning();
    (void)application.storage().wipe();
    application.lock();
    if (!link.empty()) (void)unlink(link.c_str());
    close(pty.slave);
    close(pty.master);
    return 0;
}
