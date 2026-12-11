// cs2clipei_pov — plugin POV do cs2-clipei (etapa 1: só carregamento).
//
// Injetado no CS2 como 2o -hookDllPath do HLAE customLoader (depois do
// AfxHookSource2), somente em reproducao de demo com -insecure.
// Nesta etapa a DLL nao instala hooks nem muda a HUD: ela apenas
// registra evidencia de carregamento em cs2clipei_pov.log, ao lado da
// propria DLL, para o app confirmar no job.log que o plugin carregou
// sem crash. As proximas etapas (comando no console, HUD) estao em
// plugin/PLAN.md.
//
// Fronteira extern "C" apenas, sem SDK, sem STL/RTTI/excecoes cruzando
// a fronteira (ver plugin/poc/README.md sobre ABI mingw x MSVC).
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>

#include <cstdio>
#include <cstring>

namespace {

constexpr const char* kVersion = "cs2clipei-pov 0.1.0 (etapa 1: carregamento)";
constexpr const char* kInterfaceName = "CS2CLIPEI_POV_001";
constexpr int kIfaceOk = 0;
constexpr int kIfaceFailed = 1;

class IPovPlugin {
public:
    virtual ~IPovPlugin() = default;
    virtual const char* Version() const = 0;
};

class PovPlugin final : public IPovPlugin {
public:
    const char* Version() const override { return kVersion; }
};

PovPlugin g_plugin;
HINSTANCE g_instance = nullptr;

// Escreve uma linha de evidencia de carregamento ao lado da DLL.
// Roda numa thread propria: DllMain nao deve fazer I/O (loader lock).
DWORD WINAPI LogLoadedThread(LPVOID) {
    char dllPath[MAX_PATH] = {};
    DWORD n = GetModuleFileNameA(g_instance, dllPath, MAX_PATH);
    if (n == 0 || n >= MAX_PATH) {
        return 0;
    }
    char* slash = std::strrchr(dllPath, '\\');
    if (slash == nullptr) {
        return 0;
    }
    *slash = '\0';
    char logPath[MAX_PATH] = {};
    std::snprintf(logPath, sizeof(logPath), "%s\\cs2clipei_pov.log", dllPath);

    SYSTEMTIME st{};
    GetLocalTime(&st);
    char line[512] = {};
    int len = std::snprintf(
        line, sizeof(line),
        "%04d-%02d-%02d %02d:%02d:%02d plugin carregado: %s (pid %lu)\r\n",
        st.wYear, st.wMonth, st.wDay, st.wHour, st.wMinute, st.wSecond,
        kVersion, static_cast<unsigned long>(GetCurrentProcessId()));
    if (len <= 0) {
        return 0;
    }
    HANDLE file = CreateFileA(logPath, FILE_APPEND_DATA, FILE_SHARE_READ,
                              nullptr, OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL,
                              nullptr);
    if (file == INVALID_HANDLE_VALUE) {
        return 0;
    }
    DWORD written = 0;
    WriteFile(file, line, static_cast<DWORD>(len), &written, nullptr);
    CloseHandle(file);
    return 0;
}

}  // namespace

extern "C" __declspec(dllexport) const char* cs2clipei_pov_version() {
    return g_plugin.Version();
}

extern "C" __declspec(dllexport) void* CreateInterface(const char* name,
                                                       int* return_code) {
    if (name != nullptr && std::strcmp(name, kInterfaceName) == 0) {
        if (return_code != nullptr) {
            *return_code = kIfaceOk;
        }
        return static_cast<IPovPlugin*>(&g_plugin);
    }
    if (return_code != nullptr) {
        *return_code = kIfaceFailed;
    }
    return nullptr;
}

extern "C" BOOL WINAPI DllMain(HINSTANCE instance, DWORD reason,
                               LPVOID /*reserved*/) {
    if (reason == DLL_PROCESS_ATTACH) {
        g_instance = instance;
        DisableThreadLibraryCalls(instance);
        HANDLE thread = CreateThread(nullptr, 0, LogLoadedThread, nullptr,
                                     0, nullptr);
        if (thread != nullptr) {
            CloseHandle(thread);
        }
    }
    return TRUE;
}
