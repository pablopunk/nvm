package transcribecpp

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// ChildFlag is the first argument that makes the binary load the model and transcribe what its parent sends until
// its input closes. The parent starts it when a dictation starts and ends it once dictation no longer needs it, so
// the model's memory lives only as long as the child. The transcribe.cpp library and the model file follow it.
const ChildFlag = "--nvm-speech-child"

// maxRequestSamples bounds one request: two minutes of 16 kHz audio, beyond the longest segment a dictation sends.
const maxRequestSamples = 2 * 60 * 16000

// Reply is one line the child writes: Ready once the model is loaded, then Text or Error for each request in order.
// An Error before Ready means the model could not be loaded, and the child exits.
type Reply struct {
	Ready bool   `json:"ready,omitempty"`
	Text  string `json:"text"`
	Error string `json:"error,omitempty"`
}

// maxLanguageBytes bounds a request's language code, such as "en" or "zh-Hant".
const maxLanguageBytes = 32

// WriteRequest sends 16 kHz mono samples to a child: the length of language as one byte and language, which may be
// empty to let the model detect it, then the samples' count as a little-endian uint32 and the samples.
func WriteRequest(w io.Writer, pcm []int16, language string) error {
	if len(language) > maxLanguageBytes {
		return fmt.Errorf("the language %q is too long", language)
	}
	request := make([]byte, 0, 1+len(language)+4+2*len(pcm))
	request = append(request, byte(len(language)))
	request = append(request, language...)
	request = binary.LittleEndian.AppendUint32(request, uint32(len(pcm)))
	for _, sample := range pcm {
		request = binary.LittleEndian.AppendUint16(request, uint16(sample))
	}
	_, err := w.Write(request)
	return err
}

// Main runs the child when args ask for it. handled is false for any other invocation of the binary.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) (code int, handled bool) {
	if len(args) < 2 || args[1] != ChildFlag {
		return 0, false
	}
	if len(args) != 4 {
		fmt.Fprintln(stderr, "speech recognition was started with the wrong arguments")
		return 2, true
	}
	encoder := json.NewEncoder(stdout)
	model, err := Load(args[2], args[3])
	if err != nil {
		_ = encoder.Encode(Reply{Error: err.Error()})
		return 1, true
	}
	defer model.Close()
	if err := encoder.Encode(Reply{Ready: true}); err != nil {
		return 1, true
	}
	if err := serve(bufio.NewReader(stdin), encoder, model); err != nil {
		fmt.Fprintln(stderr, err)
		return 1, true
	}
	return 0, true
}

// serve answers requests until the input ends.
func serve(in io.Reader, out *json.Encoder, model *Model) error {
	for {
		language, samples, err := readRequest(in)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		text, err := model.Transcribe(context.Background(), samples, language)
		reply := Reply{Text: text}
		if err != nil {
			reply.Error = err.Error()
		}
		if err := out.Encode(reply); err != nil {
			return err
		}
	}
}

// readRequest reads one request WriteRequest wrote. It returns io.EOF when the input ends before a request starts.
func readRequest(in io.Reader) (string, []float32, error) {
	languageLength := make([]byte, 1)
	if _, err := io.ReadFull(in, languageLength); err != nil {
		return "", nil, err
	}
	if languageLength[0] > maxLanguageBytes {
		return "", nil, fmt.Errorf("a speech request names a language of %d bytes", languageLength[0])
	}
	header := make([]byte, int(languageLength[0])+4)
	if _, err := io.ReadFull(in, header); err != nil {
		return "", nil, noEOF(err)
	}
	language := string(header[:languageLength[0]])
	count := binary.LittleEndian.Uint32(header[languageLength[0]:])
	if count > maxRequestSamples {
		return "", nil, fmt.Errorf("a speech request of %d samples is too long", count)
	}
	raw := make([]byte, 2*count)
	if _, err := io.ReadFull(in, raw); err != nil {
		return "", nil, noEOF(err)
	}
	samples := make([]float32, count)
	for i := range samples {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(raw[2*i:]))) / 32768
	}
	return language, samples, nil
}

// noEOF reports input that ends inside a request as cut off, not as the clean end between requests.
func noEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}
