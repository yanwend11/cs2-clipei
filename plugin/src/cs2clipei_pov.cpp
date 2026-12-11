// cs2clipei_pov — plugin POV do cs2-clipei (etapa 2: comando, 0.2.2).
//
// Injetado no CS2 como 2o -hookDllPath do HLAE customLoader (depois do
// AfxHookSource2), somente em reproducao de demo com -insecure.
// Etapa 1 (validada) provou o carregamento. A etapa 2 registra o
// comando `cs2clipei_pov <0|1|status>` e guarda o estado para a
// etapa 3 (HUD). Ainda NAO muda a HUD.
//
// 0.2.1 (hotfix): na v0.2.0 a thread de init chamava o ICvar a cada
// 250 ms desde o DLL_PROCESS_ATTACH, ou seja, de uma thread estranha
// durante a inicializacao do motor, antes de o sistema de cvars
// estar pronto — e o "fail-closed" chamava FindConCommand("echo")
// como teste, que e' justamente uma chamada estrangeira capaz de
// derrubar o processo. O log da DLL so tinha a linha de
// carregamento: morreu no meio, sem logar etapa nenhuma.
// Agora:
//   - so inicializa se o processo for cs2.exe;
//   - espera tier0+engine2+client carregados e estaveis por 5 s e
//     pelo menos 15 s desde o carregamento da DLL, sem tocar no
//     ICvar nesse periodo (so GetModuleHandle);
//   - loga CADA etapa imediatamente (arquivo aberto/fechado por
//     linha = flush), antes e depois de cada chamada estrangeira;
//   - cada chamada estrangeira (CreateInterface, FindConCommand,
//     RegisterConCommand, Msg) roda sob guarda VEH+setjmp: uma
//     excecao vira log + desistencia permanente, nao crash;
//   - sem IsBadReadPtr (deprecado e capaz de faultar): VirtualQuery;
//   - nao chama Msg no registro (so no callback do comando).
//
// Mecanismo: registro handle-based via ICvar ("VEngineCvar007" do
// tier0.dll CreateInterface), layouts dos headers publicos do
// hl2sdk (branch cs2). Callback e' funcao C simples, toolchain Zig
// basta. Nenhum codigo de terceiros copiado.
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>

#include <atomic>
#include <csetjmp>
#include <cstdarg>
#include <cstdint>
#include <cstdio>
#include <cstring>

namespace {

constexpr const char* kVersion = "cs2clipei-pov 0.2.2 (etapa 2: comando)";
constexpr const char* kInterfaceName = "CS2CLIPEI_POV_001";
constexpr int kIfaceOk = 0;
constexpr int kIfaceFailed = 1;

constexpr int kVtableFindConCommand = 17;
constexpr int kVtableRegisterConCommand = 42;
constexpr uint16_t kInvalidCommandIndex = 0xFFFF;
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
std::atomic<bool> g_gaveUp{false};

struct ConCommandCreation {
    const char* name;
    const char* help;
    uint64_t flags;
    void* callback;
    uint8_t callbackKind;
    uint8_t reserved[7];
    void* completionCallback;
    bool completionIsInterface;
    uint8_t reserved2[7];
};
static_assert(sizeof(ConCommandCreation) == 56, "ConCommandCreation_t layout");
static_assert(offsetof(ConCommandCreation, callback) == 24, "callback offset");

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

// Log por linha com flush (abre, escreve, fecha): se o processo
// morrer na chamada seguinte, a ultima etapa ja esta no arquivo.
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

void LogFmt(const char* fmt, ...) {
    char buf[768] = {};
    va_list ap;
    va_start(ap, fmt);
    std::vsnprintf(buf, sizeof(buf), fmt, ap);
    va_end(ap);
    LogLine(buf);
}

// ---- Guarda de excecao (VEH + setjmp) -----------------------------
// O toolchain Zig/mingw nao tem __try/__except. Um handler vetorizado
// captura AV/instrucao ilegal NA NOSSA thread enquanto uma chamada
// estrangeira esta sob guarda e volta via longjmp para o ponto de
// recuperacao.
//
// 0.2.2: o VEH NAO fica mais instalado permanentemente. Na 0.2.1 ele
// era o primeiro handler do processo inteiro, para sempre, e tocava
// thread_local em excecoes de QUALQUER thread do jogo/Steam — um
// vetor plausivel de interferencia/travamento durante a subida do
// CS2 (log parou em "[Workshop] Requesting subscribed files...").
// Agora o handler so existe durante a chamada estrangeira guardada
// (milissegundos), confere o ID da thread antes de tocar qualquer
// estado, e e' removido ao sair — inclusive no caminho do longjmp.
std::jmp_buf g_guardJmp;
std::atomic<DWORD> g_guardThread{0};
volatile DWORD g_guardCode = 0;
void* g_guardVeh = nullptr;

LONG WINAPI GuardHandler(EXCEPTION_POINTERS* info) {
    if (GetCurrentThreadId() != g_guardThread.load(std::memory_order_acquire) ||
        info == nullptr || info->ExceptionRecord == nullptr) {
        return EXCEPTION_CONTINUE_SEARCH;
    }
    DWORD code = info->ExceptionRecord->ExceptionCode;
    if (code != EXCEPTION_ACCESS_VIOLATION &&
        code != EXCEPTION_ILLEGAL_INSTRUCTION &&
        code != EXCEPTION_PRIV_INSTRUCTION &&
        code != EXCEPTION_IN_PAGE_ERROR) {
        return EXCEPTION_CONTINUE_SEARCH;
    }
    g_guardCode = code;
    std::longjmp(g_guardJmp, 1);
    return EXCEPTION_CONTINUE_SEARCH; // inalcancavel
}

bool GuardBegin() {
    g_guardThread.store(GetCurrentThreadId(), std::memory_order_release);
    g_guardVeh = AddVectoredExceptionHandler(1, GuardHandler);
    return g_guardVeh != nullptr;
}

void GuardEnd() {
    if (g_guardVeh != nullptr) {
        RemoveVectoredExceptionHandler(g_guardVeh);
        g_guardVeh = nullptr;
    }
    g_guardThread.store(0, std::memory_order_release);
}

// Resultados das chamadas guardadas em globais: locais nao-volateis
// modificados entre setjmp/longjmp tem valor indeterminado.
void* g_callPtrResult = nullptr;
uint64_t g_callU64Result = 0;

bool GuardedCreateInterface(CreateInterfaceFn fn, const char* name) {
    if (!GuardBegin()) return false;
    if (setjmp(g_guardJmp) != 0) {
        GuardEnd();
        LogFmt("EXCECAO 0x%08lx em CreateInterface(\"%s\") — desistindo do registro (fail-closed)",
               static_cast<unsigned long>(g_guardCode), name);
        return false;
    }
    g_callPtrResult = fn(name, nullptr);
    GuardEnd();
    return true;
}

bool GuardedFind(FindConCommandFn fn, void* icvar, const char* name) {
    if (!GuardBegin()) return false;
    if (setjmp(g_guardJmp) != 0) {
        GuardEnd();
        LogFmt("EXCECAO 0x%08lx em FindConCommand(\"%s\") — desistindo do registro (fail-closed)",
               static_cast<unsigned long>(g_guardCode), name);
        return false;
    }
    g_callU64Result = fn(icvar, name, false);
    GuardEnd();
    return true;
}

bool GuardedRegister(RegisterConCommandFn fn, void* icvar,
                     const ConCommandCreation* setup) {
    if (!GuardBegin()) return false;
    if (setjmp(g_guardJmp) != 0) {
        GuardEnd();
        LogFmt("EXCECAO 0x%08lx em RegisterConCommand — desistindo do registro (fail-closed)",
               static_cast<unsigned long>(g_guardCode));
        return false;
    }
    g_callU64Result = fn(icvar, setup, 0);
    GuardEnd();
    return true;
}

bool GuardedMsg(const char* text) {
    if (!GuardBegin()) return false;
    if (setjmp(g_guardJmp) != 0) {
        GuardEnd();
        LogFmt("EXCECAO 0x%08lx em Msg do tier0 — resposta so no log da DLL",
               static_cast<unsigned long>(g_guardCode));
        g_msg = nullptr;
        return false;
    }
    g_msg("%s\n", text);
    GuardEnd();
    return true;
}

void PrintStatus(const char* note) {
    char line[512] = {};
    std::snprintf(line, sizeof(line),
                  "cs2clipei-pov 0.2.2: estado=%s, etapa 2 (comando) - HUD ainda nao muda%s%s",
                  g_enabled.load() ? "on" : "off",
                  note != nullptr ? " " : "",
                  note != nullptr ? note : "");
    LogLine(line);
    if (g_msg != nullptr) {
        GuardedMsg(line);
    }
}

// Leitura segura sem IsBadReadPtr: pagina commitada, legivel, sem
// guard page. Continua sendo checagem pontual (TOCTOU), mas so
// lemos memoria do proprio processo ja estabilizado.
bool Readable(const void* ptr, size_t bytes) {
    if (ptr == nullptr || bytes == 0) return false;
    const uint8_t* p = static_cast<const uint8_t*>(ptr);
    const uint8_t* end = p + bytes;
    while (p < end) {
        MEMORY_BASIC_INFORMATION mbi{};
        if (VirtualQuery(p, &mbi, sizeof(mbi)) == 0) return false;
        if (mbi.State != MEM_COMMIT) return false;
        DWORD prot = mbi.Protect & 0xFF;
        if (prot == PAGE_NOACCESS || (mbi.Protect & PAGE_GUARD)) return false;
        if (prot != PAGE_READONLY && prot != PAGE_READWRITE &&
            prot != PAGE_WRITECOPY && prot != PAGE_EXECUTE_READ &&
            prot != PAGE_EXECUTE_READWRITE && prot != PAGE_EXECUTE_WRITECOPY) {
            return false;
        }
        const uint8_t* regionEnd =
            static_cast<const uint8_t*>(mbi.BaseAddress) + mbi.RegionSize;
        if (regionEnd <= p) return false;
        p = regionEnd;
    }
    return true;
}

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
    if (dos->e_lfanew <= 0 || dos->e_lfanew > 0x100000) return false;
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

bool ProcessIsCs2() {
    char path[MAX_PATH] = {};
    DWORD n = GetModuleFileNameA(nullptr, path, MAX_PATH);
    if (n == 0 || n >= MAX_PATH) return false;
    const char* base = std::strrchr(path, '\\');
    base = base != nullptr ? base + 1 : path;
    LogFmt("init: processo=%s", base);
    return _stricmp(base, "cs2.exe") == 0;
}

// Espera o motor subir sem tocar em nenhuma interface: so
// GetModuleHandle. Pronto = tier0+engine2+client presentes e
// estaveis por 3 s, e >= 8 s desde o carregamento da DLL.
bool WaitEngineReady() {
    const ULONGLONG start = GetTickCount64();
    ULONGLONG stableSince = 0;
    bool loggedWaiting = false;
    while (GetTickCount64() - start < 120000) {
        HMODULE tier0 = GetModuleHandleA("tier0.dll");
        HMODULE engine2 = GetModuleHandleA("engine2.dll");
        HMODULE client = GetModuleHandleA("client.dll");
        ULONGLONG now = GetTickCount64();
        if (tier0 != nullptr && engine2 != nullptr && client != nullptr) {
            if (stableSince == 0) {
                stableSince = now;
                LogFmt("init: modulos presentes (tier0=%p engine2=%p client=%p), aguardando estabilizar",
                       static_cast<void*>(tier0), static_cast<void*>(engine2),
                       static_cast<void*>(client));
            }
            if (now - stableSince >= 5000 && now - start >= 15000) {
                LogFmt("init: motor estavel apos %llu ms", now - start);
                return true;
            }
        } else {
            stableSince = 0;
            if (!loggedWaiting) {
                loggedWaiting = true;
                LogFmt("init: aguardando modulos do motor (tier0=%p engine2=%p client=%p)",
                       static_cast<void*>(tier0), static_cast<void*>(engine2),
                       static_cast<void*>(client));
            }
        }
        Sleep(500);
    }
    LogLine("init: motor nao estabilizou em 120 s — desistindo do registro (fail-closed)");
    return false;
}

// Uma tentativa de registro, ja com o motor estavel. Cada chamada
// estrangeira e' logada antes/depois e roda sob guarda.
bool TryRegisterOnce() {
    HMODULE tier0 = GetModuleHandleA("tier0.dll");
    if (tier0 == nullptr) {
        LogLine("registro: tier0.dll sumiu — desistindo (fail-closed)");
        return false;
    }
    auto createInterface = reinterpret_cast<CreateInterfaceFn>(
        GetProcAddress(tier0, "CreateInterface"));
    LogFmt("registro: tier0=%p CreateInterface=%p",
           static_cast<void*>(tier0),
           reinterpret_cast<void*>(createInterface));
    if (createInterface == nullptr) {
        LogLine("registro: tier0 sem export CreateInterface — desistindo (fail-closed)");
        return false;
    }
    if (g_msg == nullptr) {
        g_msg = reinterpret_cast<MsgFn>(GetProcAddress(tier0, "?Msg@@YAXPEBDZZ"));
        if (g_msg == nullptr) {
            g_msg = reinterpret_cast<MsgFn>(GetProcAddress(tier0, "Msg"));
        }
        if (g_msg != nullptr && !PointerInModule(reinterpret_cast<void*>(g_msg), tier0)) {
            LogLine("registro: Msg resolvido fora do tier0 — ignorando Msg");
            g_msg = nullptr;
        }
        LogFmt("registro: Msg=%p", reinterpret_cast<void*>(g_msg));
    }
    LogLine("registro: chamando CreateInterface(\"VEngineCvar007\")");
    if (!GuardedCreateInterface(createInterface, "VEngineCvar007")) return false;
    void* icvar = g_callPtrResult;
    LogFmt("registro: ICvar=%p", icvar);
    if (icvar == nullptr || !Readable(icvar, sizeof(void*))) {
        LogLine("registro: ICvar nulo/ilegivel — desistindo (fail-closed)");
        return false;
    }
    void* findPtr = VtableEntry(icvar, kVtableFindConCommand);
    void* registerPtr = VtableEntry(icvar, kVtableRegisterConCommand);
    LogFmt("registro: vtable FindConCommand[%d]=%p RegisterConCommand[%d]=%p",
           kVtableFindConCommand, findPtr,
           kVtableRegisterConCommand, registerPtr);
    if (!PointerInModule(findPtr, tier0) || !PointerInModule(registerPtr, tier0)) {
        LogLine("registro: vtable do ICvar fora do tier0 (assinatura nao bateu) — desistindo (fail-closed)");
        return false;
    }
    auto findCommand = reinterpret_cast<FindConCommandFn>(findPtr);
    LogLine("registro: chamando FindConCommand(\"echo\")");
    if (!GuardedFind(findCommand, icvar, "echo")) return false;
    uint64_t echoRef = g_callU64Result;
    LogFmt("registro: FindConCommand(\"echo\") -> 0x%llx",
           static_cast<unsigned long long>(echoRef));
    if (static_cast<uint16_t>(echoRef & 0xFFFF) == kInvalidCommandIndex) {
        LogLine("registro: \"echo\" nao encontrado (registry ainda vazio?)");
        return false; // chamador pode tentar de novo poucas vezes
    }
    LogLine("registro: chamando FindConCommand(\"cs2clipei_pov\")");
    if (!GuardedFind(findCommand, icvar, "cs2clipei_pov")) return false;
    if (static_cast<uint16_t>(g_callU64Result & 0xFFFF) != kInvalidCommandIndex) {
        g_registered.store(true);
        LogLine("registro: comando cs2clipei_pov ja estava registrado");
        return true;
    }
    ConCommandCreation setup{};
    setup.name = "cs2clipei_pov";
    setup.help = "cs2-clipei POV plugin (etapa 2): cs2clipei_pov <0|1|status>";
    setup.flags = kCommandFlags;
    setup.callback = reinterpret_cast<void*>(&CommandCallback);
    auto registerCommand = reinterpret_cast<RegisterConCommandFn>(registerPtr);
    LogLine("registro: chamando RegisterConCommand");
    if (!GuardedRegister(registerCommand, icvar, &setup)) return false;
    uint16_t index = static_cast<uint16_t>(g_callU64Result & 0xFFFF);
    LogFmt("registro: RegisterConCommand -> indice %u", static_cast<unsigned>(index));
    if (index == kInvalidCommandIndex) {
        LogLine("registro: handle invalido — desistindo (fail-closed)");
        return false;
    }
    g_registered.store(true);
    LogFmt("comando cs2clipei_pov registrado (indice %u, Msg %s)",
           static_cast<unsigned>(index),
           g_msg != nullptr ? "ok" : "indisponivel, resposta so no log");
    return true;
}

DWORD WINAPI InitThread(LPVOID) {
    char line[256] = {};
    std::snprintf(line, sizeof(line), "plugin carregado: %s", kVersion);
    LogLine(line);
    if (!ProcessIsCs2()) {
        LogLine("init: processo nao e cs2.exe (bootstrap/transitorio?) — nao inicializando");
        return 0;
    }
    LogLine("init: guarda VEH so durante chamadas estrangeiras (0.2.2, sem handler permanente)");
    if (!WaitEngineReady()) {
        g_gaveUp.store(true);
        return 0;
    }
    // Poucas tentativas espacadas, so se o registry ainda estava
    // vazio; excecao ou assinatura errada desiste na hora (o log
    // dentro de TryRegisterOnce diz o motivo).
    for (int attempt = 1; attempt <= 3 && !g_registered.load(); ++attempt) {
        LogFmt("init: tentativa de registro %d/3", attempt);
        if (TryRegisterOnce()) break;
        if (attempt < 3) Sleep(5000);
    }
    if (!g_registered.load()) {
        g_gaveUp.store(true);
        LogLine("init: comando NAO registrado; jogo segue normal com o preset sem plugin (fail-closed)");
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
