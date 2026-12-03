package real

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// toolServerDialTimeout bounds one TCP connect to a tool server. Request deadlines come from the caller.
const toolServerDialTimeout = 10 * time.Second

type toolServerHTTP struct{}

// NewToolServerHTTP returns the tool server HTTP port. Each client gets its own transport: direct connections only
// (no proxy, so the dialer sees the real destination) and a dial check against the binding's approved address class.
func NewToolServerHTTP() platform.ToolServerHTTP {
	return toolServerHTTP{}
}

func (toolServerHTTP) Client(binding platform.ToolServerBinding) *http.Client {
	dialer := &net.Dialer{Timeout: toolServerDialTimeout, Control: refuseDialOutside(binding.Target.Class)}
	transport := &http.Transport{
		Proxy:               nil,
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: toolServerDialTimeout,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        4,
		IdleConnTimeout:     90 * time.Second,
	}
	return platform.BindToolServerClient(transport, binding)
}

// refuseDialOutside is the dialer's Control hook. It sees the resolved address each socket is about to connect to and
// refuses one whose class is not the approved one, before any byte is sent.
func refuseDialOutside(class platform.AddressClass) func(string, string, syscall.RawConn) error {
	return func(_, address string, _ syscall.RawConn) error {
		addrPort, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("refusing connection to an unparsed address: %w", err)
		}
		if got := platform.AddressClassOf(addrPort.Addr()); got != class {
			return fmt.Errorf("%w: %s address, approved %s", platform.ErrToolServerAddressClass, got, class)
		}
		return nil
	}
}
