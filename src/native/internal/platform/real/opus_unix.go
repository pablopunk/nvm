//go:build darwin || linux

package real

import (
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// libopusNames are the library names tried in order. The first one that loads wins; the Linux names are the
// system packages, and the macOS paths are Homebrew's, since a dynamic loader does not search them by default.
var libopusNames = []string{
	"libopus.so.0",
	"libopus.so",
	"/opt/homebrew/lib/libopus.dylib",
	"/usr/local/lib/libopus.dylib",
	"libopus.dylib",
}

const (
	opusApplicationVOIP = 2048
	opusGetLookahead    = 4027
	opusOK              = 0
	// opusMaxPacketBytes bounds one packet; libopus recommends 4000 bytes for any frame.
	opusMaxPacketBytes = 4000
)

// libopus holds the functions of the loaded library. It is loaded once, on first use.
type libopus struct {
	encoderCreate  func(sampleRate, channels, application int32, errOut *int32) uintptr
	encode         func(encoder uintptr, pcm *int16, frameSize int32, data *byte, maxBytes int32) int32
	encoderControl func(encoder uintptr, request int32, value *int32) int32
	encoderDestroy func(encoder uintptr)
	decoderCreate  func(sampleRate, channels int32, errOut *int32) uintptr
	decode         func(decoder uintptr, data *byte, length int32, pcm *int16, frameSize int32, decodeFEC int32) int32
	decoderDestroy func(decoder uintptr)
}

var (
	libopusOnce sync.Once
	libopusLib  *libopus
	libopusErr  error
)

func loadLibopus() (*libopus, error) {
	libopusOnce.Do(func() {
		handle, err := openFirstLibrary(append(bundledLibopusPaths(), libopusNames...))
		if err != nil {
			libopusErr = fmt.Errorf("%w: libopus is not installed (%v)", platform.ErrUnsupported, err)
			return
		}
		lib := &libopus{}
		if err := bindLibopus(handle, lib); err != nil {
			libopusErr = fmt.Errorf("%w: libopus is missing a function: %v", platform.ErrUnsupported, err)
			return
		}
		libopusLib = lib
	})
	return libopusLib, libopusErr
}

// bundledLibopusPaths are the copies a packaged build ships in its resources (lib/ beside the other natives), so the
// app does not depend on a system libopus. Only the file that exists is tried.
func bundledLibopusPaths() []string {
	var paths []string
	for _, name := range []string{"libopus.dylib", "libopus.so.0"} {
		if path := existingBundledResource("lib", name); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

func openFirstLibrary(names []string) (uintptr, error) {
	var lastErr error = errors.New("no library names")
	for _, name := range names {
		handle, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err == nil {
			return handle, nil
		}
		lastErr = err
	}
	return 0, lastErr
}

// bindLibopus resolves each symbol before registering it, because RegisterLibFunc panics on a missing one.
func bindLibopus(handle uintptr, lib *libopus) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("%v", recovered)
		}
	}()
	bindings := []struct {
		name string
		bind func()
	}{
		{"opus_encoder_create", func() { purego.RegisterLibFunc(&lib.encoderCreate, handle, "opus_encoder_create") }},
		{"opus_encode", func() { purego.RegisterLibFunc(&lib.encode, handle, "opus_encode") }},
		{"opus_encoder_ctl", func() { bindEncoderControl(handle, lib) }},
		{"opus_encoder_destroy", func() { purego.RegisterLibFunc(&lib.encoderDestroy, handle, "opus_encoder_destroy") }},
		{"opus_decoder_create", func() { purego.RegisterLibFunc(&lib.decoderCreate, handle, "opus_decoder_create") }},
		{"opus_decode", func() { purego.RegisterLibFunc(&lib.decode, handle, "opus_decode") }},
		{"opus_decoder_destroy", func() { purego.RegisterLibFunc(&lib.decoderDestroy, handle, "opus_decoder_destroy") }},
	}
	for _, binding := range bindings {
		if _, symErr := purego.Dlsym(handle, binding.name); symErr != nil {
			return symErr
		}
		binding.bind()
	}
	return nil
}

// bindEncoderControl binds opus_encoder_ctl, whose value is a C variadic argument. Apple Silicon passes those on the
// stack, not in the next register, so there the call fills the six registers left after the two named arguments.
func bindEncoderControl(handle uintptr, lib *libopus) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		purego.RegisterLibFunc(&lib.encoderControl, handle, "opus_encoder_ctl")
		return
	}
	var control func(encoder uintptr, request int32, r2, r3, r4, r5, r6, r7 uintptr, value *int32) int32
	purego.RegisterLibFunc(&control, handle, "opus_encoder_ctl")
	lib.encoderControl = func(encoder uintptr, request int32, value *int32) int32 {
		return control(encoder, request, 0, 0, 0, 0, 0, 0, value)
	}
}

// opusCodec is the production platform.OpusCodec, backed by the system libopus.
type opusCodec struct{}

// NewEncoder creates a libopus encoder in VOIP mode for format.
func (opusCodec) NewEncoder(format platform.AudioFormat) (platform.OpusEncoder, error) {
	lib, err := loadLibopus()
	if err != nil {
		return nil, err
	}
	var code int32
	state := lib.encoderCreate(int32(format.SampleRate), int32(format.Channels), opusApplicationVOIP, &code)
	if code != opusOK || state == 0 {
		return nil, fmt.Errorf("libopus refused the encoder settings (error %d)", code)
	}
	encoder := &libopusEncoder{lib: lib, state: state, format: format}
	var lookahead int32
	if lib.encoderControl(state, opusGetLookahead, &lookahead) == opusOK {
		encoder.lookahead = int(lookahead)
	}
	return encoder, nil
}

// libopusEncoder encodes one 20 ms frame per call. The state is freed by Close.
type libopusEncoder struct {
	lib       *libopus
	state     uintptr
	format    platform.AudioFormat
	lookahead int
}

// Encode returns the Opus packet for one frame. The frame must hold exactly 20 ms of interleaved samples.
func (e *libopusEncoder) Encode(pcm []int16) ([]byte, error) {
	if len(pcm) == 0 || len(pcm)%e.format.Channels != 0 {
		return nil, fmt.Errorf("an Opus frame needs whole interleaved samples, got %d", len(pcm))
	}
	frameSize := int32(len(pcm) / e.format.Channels)
	out := make([]byte, opusMaxPacketBytes)
	n := e.lib.encode(e.state, &pcm[0], frameSize, &out[0], opusMaxPacketBytes)
	if n < 0 {
		return nil, fmt.Errorf("libopus failed to encode a frame (error %d)", n)
	}
	return out[:n], nil
}

// Lookahead is libopus's encoder delay in samples at the input rate.
func (e *libopusEncoder) Lookahead() int { return e.lookahead }

// Close frees the libopus state. Encode must not be called afterwards.
func (e *libopusEncoder) Close() error {
	if e.state != 0 {
		e.lib.encoderDestroy(e.state)
		e.state = 0
	}
	return nil
}

// opusMaxFrameMillis is the longest audio one Opus packet can carry.
const opusMaxFrameMillis = 120

// NewDecoder creates a libopus decoder that answers PCM in format.
func (opusCodec) NewDecoder(format platform.AudioFormat) (platform.OpusDecoder, error) {
	lib, err := loadLibopus()
	if err != nil {
		return nil, err
	}
	var code int32
	state := lib.decoderCreate(int32(format.SampleRate), int32(format.Channels), &code)
	if code != opusOK || state == 0 {
		return nil, fmt.Errorf("libopus refused the decoder settings (error %d)", code)
	}
	return &libopusDecoder{lib: lib, state: state, format: format}, nil
}

// libopusDecoder decodes one packet per call. The state is freed by Close.
type libopusDecoder struct {
	lib    *libopus
	state  uintptr
	format platform.AudioFormat
}

// Decode returns the interleaved samples of one packet.
func (d *libopusDecoder) Decode(packet []byte) ([]int16, error) {
	if len(packet) == 0 {
		return nil, errors.New("an Opus packet cannot be empty")
	}
	maxFrame := d.format.SampleRate * opusMaxFrameMillis / 1000
	pcm := make([]int16, maxFrame*d.format.Channels)
	n := d.lib.decode(d.state, &packet[0], int32(len(packet)), &pcm[0], int32(maxFrame), 0)
	if n < 0 {
		return nil, fmt.Errorf("libopus failed to decode a packet (error %d)", n)
	}
	return pcm[:int(n)*d.format.Channels], nil
}

// Close frees the libopus state. Decode must not be called afterwards.
func (d *libopusDecoder) Close() error {
	if d.state != 0 {
		d.lib.decoderDestroy(d.state)
		d.state = 0
	}
	return nil
}
