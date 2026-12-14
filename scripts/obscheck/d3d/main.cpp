// Pure synthetic color source for an isolated OBS acceptance test.
#include <windows.h>
#include <d3d11.h>
#include <dxgi1_4.h>
#include <cwchar>

static IDXGISwapChain *swapchain = nullptr;
static bool competing = false;
static bool resizePending = false;
static bool pulse = false;

static bool acquireTarget(ID3D11Device *device, ID3D11RenderTargetView **target)
{
    ID3D11Texture2D *buffer = nullptr;
    if (FAILED(swapchain->GetBuffer(0, IID_PPV_ARGS(&buffer))))
        return false;
    HRESULT result = device->CreateRenderTargetView(buffer, nullptr, target);
    buffer->Release();
    return SUCCEEDED(result);
}

static LRESULT CALLBACK windowProc(HWND window, UINT message, WPARAM w, LPARAM l)
{
    if (message == WM_APP + 29 && swapchain) {
        MONITORINFO monitor = {sizeof(monitor)};
        RECT bounds = {};
        if (!GetMonitorInfoW(MonitorFromWindow(window, MONITOR_DEFAULTTOPRIMARY), &monitor))
            return 0;
        if (w == 3) {
            BOOL exclusive = FALSE;
            if (FAILED(swapchain->GetFullscreenState(&exclusive, nullptr)) || !GetWindowRect(window, &bounds))
                return 0;
            DXGI_SWAP_CHAIN_DESC desc = {};
            if (FAILED(swapchain->GetDesc(&desc)))
                return 0;
            bool topmost = (GetWindowLongW(window, GWL_EXSTYLE) & WS_EX_TOPMOST) != 0;
            return 8 | (competing && topmost ? 16 : 0) |
                   (desc.SwapEffect == DXGI_SWAP_EFFECT_FLIP_DISCARD ? 32 : 0) |
                   (GetForegroundWindow() == window ? 1 : 0) |
                   (EqualRect(&bounds, &monitor.rcMonitor) ? 2 : 0) | (exclusive ? 4 : 0);
        }
        if (w == 5 || w == 6) {
            pulse = (w == 5);
            return 1;
        }
        if (w == 7) {
            // Simulate the same foreground game reasserting topmost without
            // a mode switch, resize, new HWND or request for activation.
            return competing && GetForegroundWindow() == window &&
                   SetWindowPos(window, HWND_TOPMOST, 0, 0, 0, 0, SWP_NOACTIVATE | SWP_NOMOVE | SWP_NOSIZE);
        }
        if (w == 0) {
            pulse = false;
            if (FAILED(swapchain->SetFullscreenState(FALSE, nullptr)))
                return 0;
            competing = false;
            resizePending = true;
            return SetWindowPos(window, HWND_NOTOPMOST, 0, 0, 320, 180, SWP_SHOWWINDOW);
        }
        if (w != 1 && w != 2 && w != 4)
            return 0;
        const RECT &r = monitor.rcMonitor;
        competing = w == 4;
        if (!SetWindowPos(window, competing ? HWND_TOPMOST : HWND_TOP, r.left, r.top, r.right - r.left,
                          r.bottom - r.top, SWP_SHOWWINDOW | SWP_FRAMECHANGED))
            return 0;
        SetForegroundWindow(window);
        resizePending = true;
        if (w == 1 || w == 4)
            return 1;
        return swapchain->SetFullscreenState(TRUE, nullptr) == S_OK;
    }
    if (message == WM_DESTROY) {
        PostQuitMessage(0);
        return 0;
    }
    return DefWindowProcW(window, message, w, l);
}

int WINAPI wWinMain(HINSTANCE instance, HINSTANCE, PWSTR title, int)
{
    wchar_t enabled[4] = {};
    if (GetEnvironmentVariableW(L"MULTISTREAM_HOSTED_CAPTURE", enabled, 4) != 1 ||
        enabled[0] != L'1' || wcsncmp(title, L"Synthetic", 9) || wcslen(title) > 100)
        return 1;
    WNDCLASSW cls = {};
    cls.hInstance = instance;
    cls.lpszClassName = title;
    cls.lpfnWndProc = windowProc;
    if (!RegisterClassW(&cls))
        return 2;
    HWND window = CreateWindowExW(WS_EX_APPWINDOW, title, title, WS_POPUP,
                                  0, 0, 320, 180, nullptr, nullptr, instance, nullptr);
    if (!window)
        return 3;
    DXGI_SWAP_CHAIN_DESC settings = {};
    settings.BufferDesc.Width = 320;
    settings.BufferDesc.Height = 180;
    settings.BufferDesc.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    settings.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
    settings.BufferCount = 2;
    settings.SampleDesc.Count = 1;
    settings.OutputWindow = window;
    settings.Windowed = TRUE;
    const bool flip = wcsncmp(title, L"SyntheticFlip", 13) == 0;
    if (flip)
        settings.SwapEffect = DXGI_SWAP_EFFECT_FLIP_DISCARD;
    ID3D11Device *device = nullptr;
    ID3D11DeviceContext *context = nullptr;
    IDXGISwapChain *chain = nullptr;
    const D3D_DRIVER_TYPE drivers[] = {D3D_DRIVER_TYPE_HARDWARE, D3D_DRIVER_TYPE_WARP};
    for (auto driver : drivers) {
        if (SUCCEEDED(D3D11CreateDeviceAndSwapChain(nullptr, driver, nullptr, 0, nullptr, 0,
                D3D11_SDK_VERSION, &settings, &chain, &device, nullptr, &context)))
            break;
    }
    if (!chain)
        return 4;
    swapchain = chain;
    ID3D11RenderTargetView *target = nullptr;
    if (!acquireTarget(device, &target))
        return 5;
    const float amber[] = {232.f / 255.f, 158.f / 255.f, 35.f / 255.f, 1.f};
    const float blue[] = {33.f / 255.f, 79.f / 255.f, 192.f / 255.f, 1.f};
    ShowWindow(window, SW_SHOWNOACTIVATE);
    MSG msg = {};
    bool running = true;
    while (running) {
        while (PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
            if (msg.message == WM_QUIT)
                running = false;
            TranslateMessage(&msg);
            DispatchMessageW(&msg);
        }
        if (running) {
            // A flip-model chain must resize its buffers after transitioning
            // to or from the exclusive state before the next Present.
            if (flip && resizePending) {
                resizePending = false;
                target->Release();
                target = nullptr;
                if (FAILED(chain->ResizeBuffers(0, 0, 0, DXGI_FORMAT_UNKNOWN, 0)) ||
                    !acquireTarget(device, &target))
                    break;
            }
            context->ClearRenderTargetView(target, pulse ? amber : blue);
            if (FAILED(chain->Present(1, 0)))
                break;
            Sleep(8);
        }
    }
    chain->SetFullscreenState(FALSE, nullptr);
    swapchain = nullptr;
    if (target)
        target->Release();
    chain->Release();
    context->Release();
    device->Release();
    return 0;
}
