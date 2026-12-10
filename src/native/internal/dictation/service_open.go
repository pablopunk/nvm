package dictation

import (
	"fmt"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// openCaptureWithRetry opens the first microphone of op's order that works, and the encoder. One try is one pass over
// the order; the passes are retried under the retry policy while the failure may pass. A Cancel ends the waits between
// tries.
func (s *Service) openCaptureWithRetry(op *operation) (platform.MicrophoneStream, platform.OpusEncoder, error) {
	var stream platform.MicrophoneStream
	var mic microphone
	err := s.cfg.Retry.do(op.ctx, func(int) error {
		var err error
		stream, mic, err = s.openFirstMicrophone(op.captureCtx, op.order)
		return err
	}, s.retryWarning("dictation.start-retry"))
	if err != nil {
		return nil, nil, err
	}
	encoder, err := s.cfg.Codec.NewEncoder(Format())
	if err != nil {
		_ = stream.Close()
		return nil, nil, fmt.Errorf("%w: %w", ErrCodec, err)
	}
	s.useMicrophone(op, mic)
	return stream, encoder, nil
}

func (s *Service) warn(event string, err error) {
	if s.cfg.Warn != nil {
		s.cfg.Warn(event, map[string]any{"error": err.Error()})
	}
}
