// cs2clipei_pov — plugin POV do cs2-clipei (0.2.3, MODO SEGURO).
//
// Injetado no CS2 como 2o -hookDllPath do HLAE customLoader (depois do
// AfxHookSource2), somente em reproducao de demo com -insecure.
// Etapa 1 (carregamento) validada no PC do Yan.
//
// Por que modo seguro: nas v0.2.0/0.2.1 a DLL tentava registrar o
// comando cs2clipei_pov via ICvar (VEngineCvar007), com indices de
// vtable derivados dos headers publicos do hl2sdk (FindConCommand=17,
// RegisterConCommand=42). No PC do Yan (2026-12-11 09:14 e 09:18, duas
// sessoes identicas) FindConCommand("echo") deu access violation
// deterministico 0xc0000005 nas 3 tentativas, e capturar o AV com
// VEH+longjmp deixou o jogo travado ("nao respondendo", console.log
// parado em "[Workshop] Requesting subscribed files..."). Ou seja: o
// indice/assinatura esta errado para esta build e "fail-closed" por
// captura de excecao NAO e' seguro — a estrategia tem que ser nao
// fazer a chamada errada.
//
// Sem indice de RegisterConCommand comprovado em fonte publica atual
// para esta build, esta versao NAO chama nenhuma interface do jogo:
// carrega, loga e fica inerte. O comando cs2clipei_pov volta quando
// houver mecanismo comprovado (validacao sem chamada destrutiva).
// Nenhum codigo de terceiros copiado.
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>

#include <cstdio>
#include <cstring>

namespace {

constexpr const char* kVersion = "cs2clipei-pov 0.2.3 (modo seguro: sem registro de comando)";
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

void LogLine(const char* text) {
    char dllPath[MAX_PATH] = {};
    DWORD n = GetModuleFileNameA(g_instance, dllPath, MAX_PATH);
    if (n == 0 || n >= MAX_PATH) return;
    char* slash = std::strrchr(dllPath, '\\');
    if (slash == nullptr) return;
    *slash = '\0';
    char logPath[MAX_PATH] = {};
    std::snprintf(logPath, sizeof(logPath), "%s\\cs2clipei_pov.log", dllPath);

    SYSTEMTIME st{};
    GetLocalTime(&st);
    char line[1024] = {};
    int len = std::snprintf(
        line, sizeof(line),
        "%04d-%02d-%02d %02d:%02d:%02d.%03d %s (pid %lu)\r\n",
        st.wYear, st.wMonth, st.wDay, st.wHour, st.wMinute, st.wSecond,
        st.wMilliseconds, text,
        static_cast<unsigned long>(GetCurrentProcessId()));
    if (len <= 0) return;
    if (len >= static_cast<int>(sizeof(line))) len = static_cast<int>(sizeof(line)) - 1;
    HANDLE file = CreateFileA(logPath, FILE_APPEND_DATA, FILE_SHARE_READ,
                              nullptr, OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL,
                              nullptr);
    if (file == INVALID_HANDLE_VALUE) return;
    DWORD written = 0;
    WriteFile(file, line, static_cast<DWORD>(len), &written, nullptr);
    FlushFileBuffers(file);
    CloseHandle(file);
}

DWORD WINAPI InitThread(LPVOID) {
    char line[384] = {};
    std::snprintf(line, sizeof(line), "plugin carregado: %s", kVersion);
    LogLine(line);
    LogLine("modo seguro: nenhuma interface do jogo chamada, comando cs2clipei_pov NAO registrado (indice ICvar nao comprovado; FindConCommand deu AV deterministico na 0.2.1)");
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
        HANDLE thread = CreateThread(nullptr, 0, InitThread, nullptr,
                                     0, nullptr);
        if (thread != nullptr) {
            CloseHandle(thread);
        }
    }
    return TRUE;
}
