// cs2clipei_pov — plugin POV do cs2-clipei (etapa 2: comando).
//
// Injetado no CS2 como 2o -hookDllPath do HLAE customLoader (depois do
// AfxHookSource2), somente em reproducao de demo com -insecure.
// Etapa 1 (validada no PC do Yan) provou o carregamento. Nesta etapa
// o plugin registra o comando de console `cs2clipei_pov <0|1|status>`
// e guarda o estado ligado/desligado para a etapa 3 (HUD). Ainda NAO
// muda a HUD.
//
// Mecanismo (pesquisado, implementacao nossa): o registro de comandos
// no Source 2 atual e' handle-based via ICvar (interface
// "VEngineCvar007" exportada por tier0.dll CreateInterface):
//   ConCommandRef ICvar::RegisterConCommand(
//       const ConCommandCreation_t& setup, uint64 nAdditionalFlags);
// Layouts conferidos nos headers publicos do hl2sdk (branch cs2,
// public/icvar.h, public/tier1/convar.h, public/tier1/utlvector.h,
// public/tier1/utlvectormemory.h, public/appframework/IAppSystem.h).
// O callback e' uma funcao C simples (FnCommandCallback_t), sem
// vtable de interface cruzando a fronteira, entao o toolchain Zig
// (mingw) basta — nao e' necessario MSVC nesta etapa.
//
// Fail-closed: antes de registrar, validamos que a vtable do ICvar
// aponta para dentro da imagem do tier0 e que FindConCommand("echo")
// encontra um comando conhecido. Se qualquer checagem falhar, nada e'
// registrado, o motivo vai para cs2clipei_pov.log e o jogo segue
// normal (o app volta ao preset POV sem plugin).
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>

#include <atomic>
#include <cstdint>
#include <cstdio>
#include <cstring>

namespace {

constexpr const char* kVersion = "cs2clipei-pov 0.2.0 (etapa 2: comando)";
constexpr const char* kInterfaceName = "CS2CLIPEI_POV_001";
constexpr int kIfaceOk = 0;
constexpr int kIfaceFailed = 1;

// Indices na vtable do ICvar: IAppSystem tem 11 virtuais
// (Connect..GetBuildType); depois, na ordem de public/icvar.h
// (hl2sdk cs2): FindConVar=11 ... FindConCommand=17 ...
// RegisterConCommand=42.
constexpr int kVtableFindConCommand = 17;
constexpr int kVtableRegisterConCommand = 42;
constexpr uint16_t kInvalidCommandIndex = 0xFFFF;
// FCVAR_CLIENTDLL (1<<3) | FCVAR_RELEASE (1<<19): comando de cliente,
// visivel em build release (sem isso ele pode nascer oculto).
constexpr uint64_t kCommandFlags = (1ull << 3) | (1ull << 19);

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
std::atomic<bool> g_enabled{false};
std::atomic<bool> g_registered{false};

// Layouts minimos espelhados dos headers publicos (ver cabecalho).
// ConCommandCreation_t : CVarCreationBase_t { nome, ajuda, flags }
//   + ConCommandCallbackInfo_t { uniao de callback, bitfields }
//   + CompletionCallbackInfo_t { uniao, bool }.
struct ConCommandCreation {
    const char* name;
    const char* help;
    uint64_t flags;
    void* callback;       // FnCommandCallback_t (funcao C simples)
    uint8_t callbackKind; // bitfields: isInterface/isVoid/isContextLess = 0
    uint8_t reserved[7];
    void* completionCallback;
    bool completionIsInterface;
    uint8_t reserved2[7];
};
static_assert(sizeof(ConCommandCreation) == 56, "ConCommandCreation_t layout");
static_assert(offsetof(ConCommandCreation, callback) == 24, "callback offset");

// CCommand: int m_nArgv0Size; CUtlVectorFixedGrowable<char,512> x2;
// CUtlVectorFixedGrowable<char*,64> m_Args. Cada vetor fixo e'
// { int m_Size; pad; T* m_pMemory; int alloc; int grow; T fixed[N] }.
template <typename T, size_t N>
struct FixedGrowable {
    int32_t size;
    int32_t pad;
    T* memory;
    int32_t allocationCount;
    int32_t growSize;
    T fixed[N];
};
struct CCommandLayout {
    int32_t argv0Size;
    int32_t pad;
    FixedGrowable<char, 512> argSBuffer;
    FixedGrowable<char, 512> argvBuffer;
    FixedGrowable<char*, 64> args;
};
static_assert(offsetof(CCommandLayout, args) == 1080, "CCommand m_Args offset");
static_assert(sizeof(CCommandLayout) == 1616, "CCommand layout");

using CreateInterfaceFn = void* (*)(const char* name, int* returnCode);
using FindConCommandFn = uint64_t (*)(void* icvar, const char* name, bool allowDefensive);
using RegisterConCommandFn = uint64_t (*)(void* icvar, const ConCommandCreation* setup, uint64_t additionalFlags);
using MsgFn = void (*)(const char* fmt, ...);

MsgFn g_msg = nullptr;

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
        "%04d-%02d-%02d %02d:%02d:%02d %s (pid %lu)\r\n",
        st.wYear, st.wMonth, st.wDay, st.wHour, st.wMinute, st.wSecond,
        text, static_cast<unsigned long>(GetCurrentProcessId()));
    if (len <= 0) return;
    if (len >= static_cast<int>(sizeof(line))) len = static_cast<int>(sizeof(line)) - 1;
    HANDLE file = CreateFileA(logPath, FILE_APPEND_DATA, FILE_SHARE_READ,
                              nullptr, OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL,
                              nullptr);
    if (file == INVALID_HANDLE_VALUE) return;
    DWORD written = 0;
    WriteFile(file, line, static_cast<DWORD>(len), &written, nullptr);
    CloseHandle(file);
}

// Resposta do comando: vai para o console do CS2 (Msg do tier0, que
// com -condebug cai no console.log que o app coleta) e para o log
// da DLL. Texto ASCII de proposito, para casar no console.log.
void PrintStatus(const char* note) {
    char line[512] = {};
    std::snprintf(line, sizeof(line),
                  "cs2clipei-pov 0.2.0: estado=%s, etapa 2 (comando) - HUD ainda nao muda%s%s",
                  g_enabled.load() ? "on" : "off",
                  note != nullptr ? " " : "",
                  note != nullptr ? note : "");
    if (g_msg != nullptr) {
        g_msg("%s\n", line);
    }
    LogLine(line);
}

bool Readable(const void* ptr, size_t bytes) {
    return ptr != nullptr && !IsBadReadPtr(ptr, bytes);
}

// Callback do comando: FnCommandCallback_t(const CCommandContext&,
// const CCommand&). Lemos argc/argv do layout espelhado com checagens
// defensivas; qualquer coisa estranha vira status, nunca crash.
void CommandCallback(const void* /*context*/, const void* command) {
    const char* arg = nullptr;
    if (Readable(command, sizeof(CCommandLayout))) {
        const auto* cmd = static_cast<const CCommandLayout*>(command);
        int32_t argc = cmd->args.size;
        char* const* argv = cmd->args.memory;
        if (argc >= 2 && argc <= 64 && Readable(argv, sizeof(char*) * 2) &&
            Readable(argv[1], 1)) {
            arg = argv[1];
        }
    }
    if (arg == nullptr || std::strcmp(arg, "status") == 0) {
        PrintStatus(nullptr);
    } else if (std::strcmp(arg, "1") == 0) {
        g_enabled.store(true);
        PrintStatus("(estado guardado para a etapa 3)");
    } else if (std::strcmp(arg, "0") == 0) {
        g_enabled.store(false);
        PrintStatus(nullptr);
    } else {
        PrintStatus("- uso: cs2clipei_pov <0|1|status>");
    }
}

bool PointerInModule(const void* ptr, HMODULE module) {
    if (ptr == nullptr || module == nullptr) return false;
    const auto* dos = reinterpret_cast<const IMAGE_DOS_HEADER*>(module);
    if (!Readable(dos, sizeof(*dos)) || dos->e_magic != IMAGE_DOS_SIGNATURE) return false;
    const auto* nt = reinterpret_cast<const IMAGE_NT_HEADERS*>(
        reinterpret_cast<const uint8_t*>(module) + dos->e_lfanew);
    if (!Readable(nt, sizeof(*nt)) || nt->Signature != IMAGE_NT_SIGNATURE) return false;
    uintptr_t base = reinterpret_cast<uintptr_t>(module);
    uintptr_t addr = reinterpret_cast<uintptr_t>(ptr);
    return addr >= base && addr < base + nt->OptionalHeader.SizeOfImage;
}

void* VtableEntry(void* object, int index) {
    if (!Readable(object, sizeof(void*))) return nullptr;
    void** vtable = *static_cast<void***>(object);
    if (!Readable(vtable, sizeof(void*) * (index + 1))) return nullptr;
    return vtable[index];
}

// Tenta registrar uma vez. Retorna true se registrou (ou ja estava),
// false se ainda nao da (tier0/ICvar nao prontos) — o chamador tenta
// de novo por um tempo. Falha definitiva tambem retorna false, mas
// loga o motivo uma unica vez via `loggedFailure`.
bool TryRegister(bool* loggedFailure) {
    HMODULE tier0 = GetModuleHandleA("tier0.dll");
    if (tier0 == nullptr) return false;
    auto createInterface = reinterpret_cast<CreateInterfaceFn>(
        GetProcAddress(tier0, "CreateInterface"));
    if (createInterface == nullptr) {
        if (!*loggedFailure) {
            *loggedFailure = true;
            LogLine("comando NAO registrado: tier0.dll sem export CreateInterface (fail-closed)");
        }
        return false;
    }
    if (g_msg == nullptr) {
        // Msg do tier0 (dbg.h), nome decorado MSVC; "Msg" puro como
        // fallback. Sem Msg o comando ainda responde no log da DLL.
        g_msg = reinterpret_cast<MsgFn>(GetProcAddress(tier0, "?Msg@@YAXPEBDZZ"));
        if (g_msg == nullptr) {
            g_msg = reinterpret_cast<MsgFn>(GetProcAddress(tier0, "Msg"));
        }
    }
    void* icvar = createInterface("VEngineCvar007", nullptr);
    if (icvar == nullptr) return false; // cvar system ainda nao subiu

    void* findPtr = VtableEntry(icvar, kVtableFindConCommand);
    void* registerPtr = VtableEntry(icvar, kVtableRegisterConCommand);
    if (!PointerInModule(findPtr, tier0) || !PointerInModule(registerPtr, tier0)) {
        if (!*loggedFailure) {
            *loggedFailure = true;
            LogLine("comando NAO registrado: vtable do ICvar fora do tier0.dll (assinatura nao bateu, fail-closed)");
        }
        return false;
    }
    auto findCommand = reinterpret_cast<FindConCommandFn>(findPtr);
    // Sanidade: um comando conhecido precisa existir antes de
    // confiarmos no indice de registro.
    uint64_t echoRef = findCommand(icvar, "echo", false);
    if (static_cast<uint16_t>(echoRef & 0xFFFF) == kInvalidCommandIndex) {
        return false; // registry ainda vazio; tenta de novo
    }
    uint64_t existing = findCommand(icvar, "cs2clipei_pov", false);
    if (static_cast<uint16_t>(existing & 0xFFFF) != kInvalidCommandIndex) {
        g_registered.store(true);
        LogLine("comando cs2clipei_pov ja estava registrado");
        return true;
    }

    ConCommandCreation setup{};
    setup.name = "cs2clipei_pov";
    setup.help = "cs2-clipei POV plugin (etapa 2): cs2clipei_pov <0|1|status>";
    setup.flags = kCommandFlags;
    setup.callback = reinterpret_cast<void*>(&CommandCallback);
    auto registerCommand = reinterpret_cast<RegisterConCommandFn>(registerPtr);
    uint64_t ref = registerCommand(icvar, &setup, 0);
    uint16_t index = static_cast<uint16_t>(ref & 0xFFFF);
    if (index == kInvalidCommandIndex) {
        if (!*loggedFailure) {
            *loggedFailure = true;
            LogLine("comando NAO registrado: RegisterConCommand retornou handle invalido (fail-closed)");
        }
        return false;
    }
    g_registered.store(true);
    char line[256] = {};
    std::snprintf(line, sizeof(line),
                  "comando cs2clipei_pov registrado (indice %u, Msg %s)",
                  static_cast<unsigned>(index),
                  g_msg != nullptr ? "ok" : "indisponivel, resposta so no log");
    LogLine(line);
    PrintStatus("(registrado)");
    return true;
}

DWORD WINAPI InitThread(LPVOID) {
    char line[256] = {};
    std::snprintf(line, sizeof(line), "plugin carregado: %s", kVersion);
    LogLine(line);
    bool loggedFailure = false;
    // A DLL entra antes do cliente inicializar; espera o sistema de
    // cvars subir (ate ~2 min) sem bloquear o jogo.
    for (int attempt = 0; attempt < 480 && !g_registered.load(); ++attempt) {
        if (TryRegister(&loggedFailure)) break;
        Sleep(250);
    }
    if (!g_registered.load() && !loggedFailure) {
        LogLine("comando NAO registrado: ICvar nao ficou pronto a tempo (fail-closed, jogo segue normal)");
    }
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
