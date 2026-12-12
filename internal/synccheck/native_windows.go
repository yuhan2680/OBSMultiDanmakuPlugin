package synccheck

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func localVolume(path string) bool {
	drive := filepath.VolumeName(path)
	if len(drive) != 2 || drive[1] != ':' || strings.Contains(path[2:], ":") {
		return false
	}
	root, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return false
	}
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_RAMDISK:
		return true
	}
	return false
}

var (
	mf           = windows.NewLazySystemDLL("mfplat.dll")
	startup      = mf.NewProc("MFStartup")
	shutdown     = mf.NewProc("MFShutdown")
	createFile   = mf.NewProc("MFCreateFile")
	createType   = mf.NewProc("MFCreateMediaType")
	createReader = windows.NewLazySystemDLL("mfreadwrite.dll").NewProc("MFCreateSourceReaderFromByteStream")
)

// Only used by the explicit offline file check. The byte stream is opened
// read-only by MFCreateFile, never by a URL resolver or a capture device.
func decodeNative(ctx context.Context, path string, v, a *track) error {
	if demuxer(path) != "mov" {
		return errors.New("请选用新版测试片的 MP4 录屏，其他格式请使用 -ffmpeg 模式")
	}
	f, err := os.Open(path)
	if err != nil {
		return errFile
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return errFile
	}
	vs, as, err := trackStarts(f, info.Size())
	if err != nil {
		return err
	}
	for _, proc := range []*windows.LazyProc{startup, shutdown, createFile, createType, createReader} {
		if proc.Find() != nil {
			return errMFUnavailable
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && err != syscall.Errno(1) {
		return errMFUnavailable
	}
	defer windows.CoUninitialize()
	if hr, _, _ := startup.Call(0x20070, 1); int32(hr) < 0 {
		return errMFUnavailable
	} // MF_VERSION, MFSTARTUP_NOSOCKET
	defer shutdown.Call()
	if err = readTrack(ctx, path, 0xfffffffc, vs, v); err != nil {
		return err
	}
	return readTrack(ctx, path, 0xfffffffd, as, a)
}

// COM interfaces and method positions from the Windows SDK mfobjects.h and
// mfreadwrite.h. Each returned interface is released on this same MTA thread.
type object struct{ table *[42]uintptr }

//go:uintptrescapes
func (o *object) call(slot int, args ...uintptr) bool {
	hr, _, _ := syscall.SyscallN(o.table[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return int32(hr) >= 0
}
func (o *object) release() { o.call(2) }

func guid(value string) windows.GUID {
	g, err := windows.GUIDFromString("{" + value + "}")
	if err != nil {
		panic("invalid built-in Media Foundation attribute")
	}
	return g
}
func mediaTag(value uint32) windows.GUID {
	return windows.GUID{Data1: value, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}
}
func (o *object) attr32(id string) uint32 {
	key := guid(id)
	var result uint32
	if !o.call(7, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&result))) {
		return 0
	}
	return result
}

func readTrack(ctx context.Context, path string, index uintptr, origin float64, dst *track) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return errFile
	}
	var stream, reader, requested *object
	if hr, _, _ := createFile.Call(1, 0, 0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&stream))); int32(hr) < 0 {
		return errFile
	}
	defer stream.release()
	if hr, _, _ := createReader.Call(uintptr(unsafe.Pointer(stream)), 0, uintptr(unsafe.Pointer(&reader))); int32(hr) < 0 {
		return errDecode
	}
	defer reader.release()
	// Disable every stream except the first of the requested kind.
	if !reader.call(4, 0xfffffffe, 0) || !reader.call(4, index, 1) {
		return errDecode
	}
	if hr, _, _ := createType.Call(uintptr(unsafe.Pointer(&requested))); int32(hr) < 0 {
		return errMFUnavailable
	}
	defer requested.release()
	majorKey := guid("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	subKey := guid("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	major, sub := mediaTag(0x73646976), mediaTag(0x3231564e) // Video, NV12
	isAudio := index == 0xfffffffd
	if isAudio {
		major, sub = mediaTag(0x73647561), mediaTag(1) // Audio, PCM
	}
	if !requested.call(24, uintptr(unsafe.Pointer(&majorKey)), uintptr(unsafe.Pointer(&major))) ||
		!requested.call(24, uintptr(unsafe.Pointer(&subKey)), uintptr(unsafe.Pointer(&sub))) ||
		!reader.call(7, index, 0, uintptr(unsafe.Pointer(requested))) {
		return errDecode
	}
	// On some H.264 recordings the decoder only learns the actual stride
	// with the first sample (MF_SOURCE_READERF_CURRENTMEDIATYPECHANGED).
	current := func() (consumeSample, error) {
		var actual *object
		if !reader.call(6, index, uintptr(unsafe.Pointer(&actual))) {
			return nil, errDecode
		}
		defer actual.release()
		var tag windows.GUID
		if !actual.call(10, uintptr(unsafe.Pointer(&subKey)), uintptr(unsafe.Pointer(&tag))) || tag != sub {
			return nil, errDecode
		}
		return decoder(actual, isAudio, dst)
	}
	var consume consumeSample
	var base int64
	for n := 0; n < scanSeconds*500; n++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var sample *object
		var flags uint32
		var pts int64
		ok := reader.call(9, index, 0, 0, uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&pts)), uintptr(unsafe.Pointer(&sample)))
		if flags&0x20 != 0 {
			consume = nil
		}
		if sample != nil {
			if ok && flags&1 == 0 && consume == nil {
				consume, err = current()
			}
			if !dst.seen {
				base = pts
			}
			if ok && flags&1 == 0 && err == nil && pts-base < scanSeconds*1e7 {
				err = consumeBuffer(sample, origin+float64(pts-base)/1e7, consume)
			}
			sample.release()
		}
		if !ok || flags&1 != 0 {
			return errDecode
		}
		if err != nil {
			return err
		}
		if flags&2 != 0 || pts-base >= scanSeconds*1e7 {
			return nil
		}
	}
	return errDecode
}

type consumeSample func(float64, []byte) error

func consumeBuffer(sample *object, at float64, consume consumeSample) error {
	var buf *object
	if !sample.call(41, uintptr(unsafe.Pointer(&buf))) {
		return errDecode
	}
	defer buf.release()
	var data *byte
	var size uint32
	if !buf.call(3, uintptr(unsafe.Pointer(&data)), 0, uintptr(unsafe.Pointer(&size))) {
		return errDecode
	}
	defer buf.call(4)
	if data == nil || size == 0 || size > 32<<20 {
		return errDecode
	}
	// No reference to locked media buffers escapes consume.
	return consume(at, unsafe.Slice(data, int(size)))
}

func decoder(t *object, audio bool, dst *track) (consumeSample, error) {
	if audio {
		channels := int(t.attr32("37e48bf5-645e-4c5b-89de-ada9e29b696a"))
		rate := int(t.attr32("5faeeae7-0290-4c31-9e8a-c534f68d9dba"))
		bits := t.attr32("f2deb57f-40fa-4764-aa33-ed4f2d1ff669")
		if channels < 1 || channels > 8 || rate < 8000 || rate > 192000 || bits != 16 {
			return nil, errDecode
		}
		return pcmDetector(channels, rate, dst), nil
	}
	frameKey := guid("1652c33d-d6b2-4012-b834-72030849a37d")
	var size uint64
	if !t.call(8, uintptr(unsafe.Pointer(&frameKey)), uintptr(unsafe.Pointer(&size))) {
		return nil, errDecode
	}
	w, h := int(size>>32), int(uint32(size))
	stride := int(t.attr32("644b4e48-1e02-4516-b0eb-c01ca9d49ac6"))
	if stride == 0 {
		stride = w
	}
	if w < 24 || h < 24 || w > 4096 || h > 4096 || stride < w || stride > 8192 {
		return nil, errDecode
	}
	return func(at float64, b []byte) error {
		if len(b) < stride*h {
			return errDecode
		}
		// Sample the centre of the Y plane, well inside the white square.
		var sum int
		for y := 0; y < 12; y++ {
			for x := 0; x < 12; x++ {
				sum += int(b[(h/2+(y-6)*h/144)*stride+w/2+(x-6)*w/144])
			}
		}
		return dst.observe(at, sum > 160*144)
	}, nil
}

// A Goertzel bin at 880 Hz in each 10 ms window. Some Windows AAC decoders
// report the same timestamp for priming and the next buffer. Account for
// decoded PCM samples once, while preserving the original movie offset,
// forward gaps and rejecting a significant discontinuity.
func pcmDetector(channels, rate int, dst *track) consumeSample {
	coeff := 2 * math.Cos(2*math.Pi*880/float64(rate))
	next := math.Inf(-1)
	return func(at float64, b []byte) error {
		block := 2 * channels
		if len(b)%block != 0 || len(b) > block*rate {
			return errDecode
		}
		frames := len(b) / block
		if next-at > 0.05 {
			return errTime
		}
		at = max(at, next)
		next = at + float64(frames)/float64(rate)
		for i := 0; i < frames; i += rate / 100 {
			n := min(rate/100, frames-i)
			if n < rate/200 {
				break
			}
			var s1, s2, energy float64
			for j := i; j < i+n; j++ {
				var value float64
				for c := 0; c < channels; c++ {
					value += float64(int16(binary.LittleEndian.Uint16(b[j*block+2*c:])))
				}
				value /= 32768 * float64(channels)
				energy += value * value
				s1, s2 = value+coeff*s1-s2, s1
			}
			power := s1*s1 + s2*s2 - coeff*s1*s2
			strong := energy/float64(n) > 0.00004 && power > 0.25*float64(n)*energy
			if err := dst.observe(at+float64(i)/float64(rate), strong); err != nil {
				return err
			}
		}
		return nil
	}
}
