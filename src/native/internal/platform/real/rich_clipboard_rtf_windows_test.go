package real

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func TestWindowsClipboardLeavesRTFWritesToThePlainTextFallback(t *testing.T) {
	if _, offers := any(&clipboard{}).(platform.RTFClipboard); offers {
		t.Fatal("the Windows clipboard offers RTF writes that no Windows app reads")
	}
}
