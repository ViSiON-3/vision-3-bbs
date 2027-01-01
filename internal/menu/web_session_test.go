package menu

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/acs"
	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/telnetserver"
	"github.com/ViSiON-3/vision-3-bbs/internal/webterm"
)

func testTelnetAdapter(t *testing.T) *telnetserver.TelnetSessionAdapter {
	t.Helper()
	a, b := net.Pipe()
	s := telnetserver.NewTelnetSessionAdapter(telnetserver.NewTelnetConn(tcpPipe{a}))
	t.Cleanup(func() { _ = s.Close(); _ = b.Close() })
	return s
}

type tcpPipe struct{ net.Conn }

func (tcpPipe) RemoteAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(203, 0, 113, 5), Port: 1} }

// A browser cannot speak ZMODEM, so a web caller must be told so and not be
// offered a protocol, whatever protocols.json holds.
func TestWebCallerIsRefusedTransfers(t *testing.T) {
	e := &MenuExecutor{}
	web := &webterm.Session{TelnetSessionAdapter: testTelnetAdapter(t)}
	_, ok, err := e.selectTransferProtocol(web, nil, ansi.OutputModeUTF8)
	if ok || !errors.Is(err, errWebTransfer) {
		t.Fatalf("web: ok %v, err %v; want errWebTransfer", ok, err)
	}
	if text := protocolSelectionErrorText(err); !strings.Contains(text, "SSH or telnet") {
		t.Errorf("the caller is told %q", text)
	}
	// Telnet still gets as far as looking for protocols.
	if _, _, err := e.selectTransferProtocol(testTelnetAdapter(t), nil, ansi.OutputModeUTF8); errors.Is(err, errWebTransfer) {
		t.Errorf("telnet caller refused as a web one: %v", err)
	}
}

// CONN=ssh can guard what a sysop wants only encrypted callers to reach.
func TestWebCallerTransport(t *testing.T) {
	web := &webterm.Session{TelnetSessionAdapter: testTelnetAdapter(t)}
	if got := (acsSession{web}).Transport(); got != acs.TransportWeb {
		t.Errorf("web transport = %q", got)
	}
	if got := (acsSession{testTelnetAdapter(t)}).Transport(); got != acs.TransportTelnet {
		t.Errorf("telnet transport = %q", got)
	}
}
