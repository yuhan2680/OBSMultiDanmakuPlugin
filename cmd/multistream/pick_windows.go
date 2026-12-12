package main

import (
	"errors"
	"runtime"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// OPENFILENAMEW (commdlg.h). Do not pass selected paths via cmd.exe.
type openFileName struct {
	size                           uint32
	owner, instance                uintptr
	filter, custom                 *uint16
	maxCustom, filterIndex         uint32
	file                           *uint16
	maxFile                        uint32
	fileTitle                      *uint16
	maxTitle                       uint32
	initialDir, title              *uint16
	flags                          uint32
	fileOffset, extension          uint16
	defaultExt                     *uint16
	data, hook, template, reserved uintptr
	reservedFlags, flagsEx         uint32
}

func chooseRecording(ffmpeg bool, prompt string) (string, error) {
	pattern := "*.mp4;*.mov;*.m4v"
	if ffmpeg {
		pattern += ";*.mkv;*.webm;*.flv"
	}
	return chooseLocalFile(prompt, "本地录屏", pattern)
}

func chooseReport(prompt string) (string, error) {
	return chooseLocalFile(prompt, "本机报告", "*.json")
}

func chooseLocalFile(prompt, label, pattern string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dlg := windows.NewLazySystemDLL("comdlg32.dll")
	filter := utf16.Encode([]rune(label + "\x00" + pattern + "\x00\x00"))
	title, _ := windows.UTF16PtrFromString(prompt)
	name := make([]uint16, 32768)
	opts := openFileName{
		filter: &filter[0], filterIndex: 1, title: title, file: &name[0], maxFile: uint32(len(name)),
		// EXPLORER, DONTADDTORECENT, FILEMUSTEXIST, PATHMUSTEXIST,
		// NOCHANGEDIR and HIDEREADONLY.
		flags: 0x80000 | 0x02000000 | 0x1000 | 0x0800 | 0x8 | 0x4,
	}
	opts.size = uint32(unsafe.Sizeof(opts))
	ret, _, _ := dlg.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&opts)))
	if ret == 0 {
		if code, _, _ := dlg.NewProc("CommDlgExtendedError").Call(); code != 0 {
			return "", errors.New("无法打开文件选择窗口，请在终端中直接指定本机文件路径")
		}
		return "", nil
	}
	return windows.UTF16ToString(name), nil
}
