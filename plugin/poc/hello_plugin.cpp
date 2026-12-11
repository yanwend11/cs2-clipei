// PoC: prova de compilacao de DLL Windows x64 neste ambiente Linux.
// Sem nenhuma dependencia de SDK do Source 2: so DllMain + exports C.
//
// O formato de CreateInterface imita o ponto de entrada de plugins
// Source/Source 2: extern "C", recebe (nome da interface, returnCode)
// e devolve um ponteiro para o objeto da interface (ou nullptr).
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>

#include <cstring>

namespace {

// Interface abstrata minima, no espirito das interfaces do Source 2
// (classe abstrata, metodos virtuais puros, sem STL/RTTI/excecoes
// cruzando a fronteira).
class IHelloPov {
public:
    virtual ~IHelloPov() = default;
    virtual const char* Version() const = 0;
};

class HelloPov final : public IHelloPov {
public:
    const char* Version() const override {
        return "cs2clipei-pov-poc 0.0.1";
    }
};

// Instancia unica, estatica: o plugin real nao deve alocar objetos
// cuja destruicao dependa de outro runtime/CRT.
HelloPov g_hello;

constexpr const char* kInterfaceName = "CS2CLIPEI_POV_001";
constexpr int kIfaceOk = 0;
constexpr int kIfaceFailed = 1;

}  // namespace

extern "C" __declspec(dllexport) const char* cs2clipei_pov_version() {
    return g_hello.Version();
}

extern "C" __declspec(dllexport) void* CreateInterface(const char* name,
                                                       int* return_code) {
    if (name != nullptr && std::strcmp(name, kInterfaceName) == 0) {
        if (return_code != nullptr) {
            *return_code = kIfaceOk;
        }
        return static_cast<IHelloPov*>(&g_hello);
    }
    if (return_code != nullptr) {
        *return_code = kIfaceFailed;
    }
    return nullptr;
}

extern "C" BOOL WINAPI DllMain(HINSTANCE instance, DWORD reason,
                               LPVOID /*reserved*/) {
    if (reason == DLL_PROCESS_ATTACH) {
        DisableThreadLibraryCalls(instance);
    }
    return TRUE;
}
