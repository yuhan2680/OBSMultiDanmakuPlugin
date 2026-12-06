// Pure synthetic color source for an isolated OBS acceptance test.
#include <windows.h>
#include <d3d11.h>
#include <cwchar>

static IDXGISwapChain *swapchain = nullptr;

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
            return 8 | (GetForegroundWindow() == window ? 1 : 0) |
                   (EqualRect(&bounds, &monitor.rcMonitor) ? 2 : 0) | (exclusive ? 4 : 0);
        }
        if (w == 0) {
            if (FAILED(swapchain->SetFullscreenState(FALSE, nullptr)))
                return 0;
            return SetWindowPos(window, HWND_TOP, 0, 0, 320, 180, SWP_SHOWWINDOW);
        }
        if (w != 1 && w != 2)
            return 0;
        const RECT &r = monitor.rcMonitor;
        if (!SetWindowPos(window, HWND_TOP, r.left, r.top, r.right - r.left,
                          r.bottom - r.top, SWP_SHOWWINDOW | SWP_FRAMECHANGED))
            return 0;
        SetForegroundWindow(window);
        if (w == 1)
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
    ID3D11Texture2D *backBuffer = nullptr;
    if (FAILED(chain->GetBuffer(0, IID_PPV_ARGS(&backBuffer))))
        return 5;
    ID3D11RenderTargetView *target = nullptr;
    if (FAILED(device->CreateRenderTargetView(backBuffer, nullptr, &target)))
        return 6;
    backBuffer->Release();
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
            context->ClearRenderTargetView(target, blue);
            if (FAILED(chain->Present(1, 0)))
                break;
            Sleep(8);
        }
    }
    chain->SetFullscreenState(FALSE, nullptr);
    swapchain = nullptr;
    target->Release();
    chain->Release();
    context->Release();
    device->Release();
    return 0;
}
