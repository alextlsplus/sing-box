package transport

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"

	mDNS "github.com/miekg/dns"
)

// emptyReadConn reports every read as a successful zero-byte read until it is
// closed, like a UDP socket whose flow was torn down by a macOS content filter.
type emptyReadConn struct {
	reads     *atomic.Int64
	closeOnce sync.Once
	closed    chan struct{}
}

func (c *emptyReadConn) Read(b []byte) (int, error) {
	select {
	case <-c.closed:
		return 0, net.ErrClosed
	default:
	}
	c.reads.Add(1)
	return 0, nil
}

func (c *emptyReadConn) Write(b []byte) (int, error) {
	select {
	case <-c.closed:
		return 0, net.ErrClosed
	default:
		return len(b), nil
	}
}

func (c *emptyReadConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

func (c *emptyReadConn) LocalAddr() net.Addr              { return &net.UDPAddr{} }
func (c *emptyReadConn) RemoteAddr() net.Addr             { return &net.UDPAddr{} }
func (c *emptyReadConn) SetDeadline(time.Time) error      { return nil }
func (c *emptyReadConn) SetReadDeadline(time.Time) error  { return nil }
func (c *emptyReadConn) SetWriteDeadline(time.Time) error { return nil }

type emptyReadDialer struct {
	dials atomic.Int64
	reads atomic.Int64
}

func (d *emptyReadDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.dials.Add(1)
	return &emptyReadConn{reads: &d.reads, closed: make(chan struct{})}, nil
}

func (d *emptyReadDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

func TestUDPTransportDropsConnOnEmptyRead(t *testing.T) {
	t.Parallel()
	transportDialer := &emptyReadDialer{}
	transport := NewUDPRaw(log.NewNOPFactory().Logger(), boxDNS.NewTransportAdapter(C.DNSTypeUDP, "test", nil), transportDialer, M.ParseSocksaddrHostPort("127.0.0.1", 53))
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())
	err := transport.Start(adapter.StartStateStart, scope)
	if err != nil {
		t.Fatal(err)
	}
	defer scope.Close()

	message := new(mDNS.Msg)
	message.SetQuestion("example.com.", mDNS.TypeA)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = transport.Exchange(ctx, message)
	if err == nil {
		t.Fatal("expected the exchange to fail without a response")
	}
	// Each zero-byte read must end the connection; before the fix recvLoop
	// kept reading the same socket in a busy loop until the query timed out.
	if reads, dials := transportDialer.reads.Load(), transportDialer.dials.Load(); reads > dials+1 {
		t.Fatalf("recvLoop read an empty socket %d times over %d connections", reads, dials)
	}
}
