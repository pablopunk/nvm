package real

import (
	"strings"
	"testing"
)

func TestTheSpeechChildKeepsTheLastThingItPrinted(t *testing.T) {
	buffer := &tailBuffer{limit: 64}
	_, _ = buffer.Write([]byte(strings.Repeat("start-up log\n", 100)))
	_, _ = buffer.Write([]byte("a speech request of 2878720 samples is too long\n"))
	if got := buffer.String(); !strings.HasSuffix(got, "a speech request of 2878720 samples is too long\n") || len(got) > 64 {
		t.Fatalf("kept %q; want the last 64 bytes, ending with the reason", got)
	}
}

func TestSpeechDiagnosticsKeepTheCrashHeaderAndTail(t *testing.T) {
	buffer := &tailBuffer{headLimit: 24, limit: 32}
	_, _ = buffer.Write([]byte("SIGILL: illegal instruction\n" + strings.Repeat("runtime stack\n", 100) + "registers\n"))
	got := buffer.String()
	if !strings.HasPrefix(got, "SIGILL: illegal") || !strings.HasSuffix(got, "registers\n") || len(got) > 64 {
		t.Fatalf("diagnostic = %q", got)
	}
}
