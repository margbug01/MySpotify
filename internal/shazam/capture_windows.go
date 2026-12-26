package shazam

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Recording goes through WASAPI, in shared mode: from the default output
// as a loopback, which hears what every app plays, or from the default
// microphone. Each interface is called through its table of methods, as
// the app calls the rest of Windows, with no cgo.

// CanRecord is whether Record records on this system.
const CanRecord = true

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	clsidMMDeviceEnumerator = guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = guid{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient         = guid{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioCaptureClient  = guid{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
	subtypeFloat            = guid{0x00000003, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71}}
	subtypePCM              = guid{0x00000001, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71}}
)

const (
	coinitMultithreaded = 0x0
	clsctxAll           = 0x17
	rpcEChangedMode     = 0x80010106
	eRender, eCapture   = 0, 1
	eConsole            = 0
	streamFlagsLoopback = 0x00020000
	bufferFlagsSilent   = 0x2
	audclntENotFound    = 0x80070490 // no device of the kind, as E_NOTFOUND
)

// comObject is what a COM interface points to: its table of methods.
type comObject struct{ methods *[16]uintptr }

// com is a COM interface.
type com = *comObject

// call calls the interface's method at index i of its table, the object
// itself the first argument, and returns its HRESULT.
func (o *comObject) call(i int, args ...uintptr) uint32 {
	r, _, _ := syscall.SyscallN(o.methods[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return uint32(r)
}

func (o *comObject) release() {
	if o != nil {
		o.call(2)
	}
}

// waveFormat is WAVEFORMATEXTENSIBLE, as far as it is read.
type waveFormat struct {
	tag            uint16
	channels       uint16
	rate           uint32
	bytesPerSecond uint32
	blockAlign     uint16
	bits           uint16
	extra          uint16
	validBits      uint16
	channelMask    uint32
	subtype        guid
}

// sampleKind is how the device's samples are stored.
type sampleKind int

const (
	float32Samples sampleKind = iota
	int16Samples
	int32Samples
	int24Samples
)

// kindOf is the kind of the samples of format f, or an error for one not
// read.
func kindOf(f *waveFormat) (sampleKind, error) {
	tag := f.tag
	if tag == 0xFFFE && f.extra >= 22 { // WAVE_FORMAT_EXTENSIBLE
		switch f.subtype {
		case subtypeFloat:
			tag = 3
		case subtypePCM:
			tag = 1
		}
	}
	switch {
	case tag == 3 && f.bits == 32:
		return float32Samples, nil
	case tag == 1 && f.bits == 16:
		return int16Samples, nil
	case tag == 1 && f.bits == 32:
		return int32Samples, nil
	case tag == 1 && f.bits == 24:
		return int24Samples, nil
	}
	return 0, fmt.Errorf("shazam: device format %#x of %d bits", f.tag, f.bits)
}

// Record records d of what src hears, and returns it as floats from -1 to
// 1, interleaved, with the rate and channels they are at, for Mono16k.
// level, if set, is called with the loudness of each packet, from 0 to 1,
// on the recording's own goroutine. ctx ends it early, keeping what was
// recorded. From the system, nothing playing, packets don't come at all:
// what Record returns is then shorter than d, or empty.
func Record(ctx context.Context, src Source, d time.Duration, level func(float32)) (samples []float32, rate, channels int, err error) {
	if err := ole32.Load(); err != nil {
		return nil, 0, 0, ErrNoRecording
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded); uint32(hr) != rpcEChangedMode {
		if int32(hr) < 0 {
			return nil, 0, 0, fmt.Errorf("shazam: CoInitializeEx: %#x", uint32(hr))
		}
		defer procCoUninitialize.Call()
	}

	var enum com
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(&enum))); int32(hr) < 0 {
		return nil, 0, 0, fmt.Errorf("shazam: MMDeviceEnumerator: %#x", uint32(hr))
	}
	defer enum.release()

	flow, flags := uintptr(eCapture), uintptr(0)
	if src == System {
		flow, flags = eRender, streamFlagsLoopback
	}
	var device com
	if hr := enum.call(4, flow, eConsole, uintptr(unsafe.Pointer(&device))); hr != 0 {
		if hr == audclntENotFound {
			return nil, 0, 0, ErrNoDevice
		}
		return nil, 0, 0, fmt.Errorf("shazam: GetDefaultAudioEndpoint: %#x", hr)
	}
	defer device.release()

	var client com
	if hr := device.call(3, uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&client))); hr != 0 {
		return nil, 0, 0, fmt.Errorf("shazam: Activate: %#x", hr)
	}
	defer client.release()

	var format *waveFormat
	if hr := client.call(8, uintptr(unsafe.Pointer(&format))); hr != 0 {
		return nil, 0, 0, fmt.Errorf("shazam: GetMixFormat: %#x", hr)
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(format)))
	kind, err := kindOf(format)
	if err != nil {
		return nil, 0, 0, err
	}
	rate, channels = int(format.rate), int(format.channels)
	frameBytes := int(format.blockAlign)

	const second = 10_000_000 // in the 100 ns WASAPI counts in
	if hr := client.call(3, 0, flags, second, 0, uintptr(unsafe.Pointer(format)), 0); hr != 0 {
		return nil, 0, 0, fmt.Errorf("shazam: Initialize: %#x", hr)
	}
	var capture com
	if hr := client.call(14, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&capture))); hr != 0 {
		return nil, 0, 0, fmt.Errorf("shazam: GetService: %#x", hr)
	}
	defer capture.release()
	if hr := client.call(10); hr != 0 {
		return nil, 0, 0, fmt.Errorf("shazam: Start: %#x", hr)
	}
	defer client.call(11)

	samples = make([]float32, 0, int(d.Seconds()+1)*rate*channels)
	end := time.Now().Add(d)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for time.Now().Before(end) {
		select {
		case <-ctx.Done():
			return samples, rate, channels, nil
		case <-tick.C:
		}
		for {
			var packet uint32
			if hr := capture.call(5, uintptr(unsafe.Pointer(&packet))); hr != 0 {
				return samples, rate, channels, fmt.Errorf("shazam: GetNextPacketSize: %#x", hr)
			}
			if packet == 0 {
				break
			}
			var data *byte
			var frames, bufFlags uint32
			if hr := capture.call(3, uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&frames)), uintptr(unsafe.Pointer(&bufFlags)), 0, 0); hr != 0 {
				return samples, rate, channels, fmt.Errorf("shazam: GetBuffer: %#x", hr)
			}
			n := int(frames) * channels
			start := len(samples)
			if bufFlags&bufferFlagsSilent != 0 || data == nil {
				samples = append(samples, make([]float32, n)...)
			} else {
				samples = appendSamples(samples, unsafe.Slice(data, int(frames)*frameBytes), kind, n)
			}
			capture.call(4, uintptr(frames))
			if level != nil && n > 0 {
				level(loudness(samples[start:]))
			}
		}
	}
	return samples, rate, channels, nil
}

// appendSamples appends the n samples of b, of kind k, as floats.
func appendSamples(out []float32, b []byte, k sampleKind, n int) []float32 {
	le := binary.LittleEndian
	for i := range n {
		var v float32
		switch k {
		case float32Samples:
			v = math.Float32frombits(le.Uint32(b[4*i:]))
		case int16Samples:
			v = float32(int16(le.Uint16(b[2*i:]))) / 32768
		case int32Samples:
			v = float32(int32(le.Uint32(b[4*i:]))) / (1 << 31)
		case int24Samples:
			v = float32(int32(uint32(b[3*i])<<8|uint32(b[3*i+1])<<16|uint32(b[3*i+2])<<24)) / (1 << 31)
		}
		out = append(out, v)
	}
	return out
}
