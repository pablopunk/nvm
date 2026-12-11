// Package transcribecpp transcribes speech on the device with a GGUF speech model on transcribe.cpp, which reads a
// whole recording at once, on the GPU where there is one. The model runs in a child process of the app (see child.go),
// so its memory is given back as soon as dictation no longer needs it.
//
// Layer: platform. The package loads the transcribe.cpp library with purego and imports the standard library.
package transcribecpp

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"unsafe"
)

// statusOK is transcribe_status TRANSCRIBE_OK.
const statusOK = 0

// timestampsNone is TRANSCRIBE_TIMESTAMPS_NONE: dictation needs the text only, and word timings cost extra work.
const timestampsNone = 0

// minimumSamples is the shortest audio a run gets, padded with silence after the speech, as Hex pads it: 1.5 s.
const minimumSamples = 24000

// library holds the transcribe.cpp functions the model uses.
type library struct {
	open       func(path string, loadParams, sessionParams uintptr, out *uintptr) int32
	run        func(session uintptr, pcm *float32, samples int32, params *runParams) int32
	initParams func(params *runParams)
	fullText   func(session uintptr) string
	close      func(session uintptr)
	status     func(status int32) string
}

// runParams mirrors struct transcribe_run_params of transcribe.cpp v0.6.0 on a 64-bit system. spare takes what a
// newer library's transcribe_run_params_init writes past the end, so a library built from another header cannot
// write over other memory; checkRunParamsLayout then refuses it.
type runParams struct {
	structSize uint64
	_          int32 // task
	timestamps int32
	_          int32 // pnc
	_          int32 // itn
	_          int32 // diarize
	language   *byte
	_          *byte   // target_language
	_          bool    // keep_special_tags
	_          uintptr // family
	_          int32   // spec_k_drafts
	_          uintptr // vocabulary
	_          int32   // n_vocabulary
	_          *byte   // prompt
	_          *byte   // prefix
	_          int32   // transcript_style
	_          int32
	spare      [256]byte
}

// runParamsSize is sizeof(struct transcribe_run_params) in the header the app is built against: 112 bytes.
const runParamsSize = unsafe.Offsetof(runParams{}.spare)

// Model is a loaded speech model. It is not safe for concurrent use.
type Model struct {
	lib     *library
	session uintptr
}

// Load opens the model file at modelPath on the transcribe.cpp library at libraryPath.
func Load(libraryPath, modelPath string) (*Model, error) {
	lib, err := loadLibrary(libraryPath)
	if err != nil {
		return nil, err
	}
	if err := checkRunParamsLayout(lib); err != nil {
		return nil, err
	}
	var session uintptr
	if status := lib.open(modelPath, 0, 0, &session); status != statusOK || session == 0 {
		return nil, fmt.Errorf("load the speech model: %s", lib.status(status))
	}
	return &Model{lib: lib, session: session}, nil
}

// checkRunParamsLayout refuses a library whose run parameters are not the size the app writes them at.
func checkRunParamsLayout(lib *library) error {
	var params runParams
	lib.initParams(&params)
	if uintptr(params.structSize) != runParamsSize {
		return fmt.Errorf("the speech runtime's run parameters are %d bytes, not the %d this app was built for", params.structSize, runParamsSize)
	}
	return nil
}

// Close releases the model.
func (m *Model) Close() {
	if m.session != 0 {
		m.lib.close(m.session)
		m.session = 0
	}
}

// Transcribe returns the text of 16 kHz mono samples in -1..1, read whole. language is a short code the model lists,
// such as "en"; an empty language lets the model detect it.
func (m *Model) Transcribe(ctx context.Context, samples []float32, language string) (string, error) {
	if len(samples) == 0 {
		return "", nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if m.session == 0 {
		return "", errors.New("the speech model is closed")
	}
	if len(samples) < minimumSamples {
		samples = append(samples, make([]float32, minimumSamples-len(samples))...)
	}
	var params runParams
	m.lib.initParams(&params)
	params.timestamps = timestampsNone
	languageText := cString(language)
	if languageText != nil {
		params.language = &languageText[0]
	}
	status := m.lib.run(m.session, &samples[0], int32(len(samples)), &params)
	runtime.KeepAlive(languageText)
	if status != statusOK {
		return "", fmt.Errorf("transcribe: %s", m.lib.status(status))
	}
	return m.lib.fullText(m.session), nil
}

// cString is text with a closing NUL for C, or nil for empty text, which C reads as NULL.
func cString(text string) []byte {
	if text == "" {
		return nil
	}
	return append([]byte(text), 0)
}
