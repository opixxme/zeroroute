package branddns

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestIsBrandHost(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{"www.codebuddy.ai", true},
		{"codebuddy.ai", true},
		{"api.codebuddy.ai", true},
		{"www.workbuddy.ai", true},
		{"workbuddy.ai", true},
		{"deep.api.workbuddy.ai", true},
		{"WWW.CODEBUDDY.AI", true},
		{"www.codebuddy.ai.", true},
		{"codebuddy.ai.evil.com", false},
		{"notcodebuddy.ai", false},
		{"codebuddy.com", false},
		{"api.openai.com", false},
		{"", false},
		{"127.0.0.1", false},
	}
	for _, tt := range tests {
		if got := IsBrandHost(tt.host); got != tt.want {
			t.Errorf("IsBrandHost(%q) = %v, want %v", tt.host, got, tt.want)
		}
	}
}

func TestUsableBrandIP(t *testing.T) {
	tests := []struct {
		ip   string
		want string
	}{
		{"43.174.57.1", "43.174.57.1"},
		{"93.184.216.34", "93.184.216.34"},
		{"0.0.0.1", ""},
		{"0.0.0.0", ""},
		{"127.0.0.1", ""},
		{"10.0.0.5", ""},
		{"192.168.1.1", ""},
		{"::1", ""},
		{"2001:db8::1", ""},
	}
	for _, tt := range tests {
		if got := usableBrandIP(net.ParseIP(tt.ip)); got != tt.want {
			t.Errorf("usableBrandIP(%q) = %q, want %q", tt.ip, got, tt.want)
		}
	}
	if got := usableBrandIP(nil); got != "" {
		t.Errorf("usableBrandIP(nil) = %q, want empty", got)
	}
}

// fakeDNSServer answers every A query with answerIP ("": NXDOMAIN) over
// TCP DNS framing (2-byte length prefix + message), the framing the
// resolver uses when Dial hands it a TCP connection. It speaks just enough
// DNS wire format for net.Resolver to accept the reply: the query's id
// and question are echoed, one A answer follows.
type fakeDNSServer struct {
	ln       net.Listener
	answerIP string
	mu       sync.Mutex
	queries  int
}

func newFakeDNSServer(t *testing.T, answerIP string) *fakeDNSServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	s := &fakeDNSServer{ln: ln, answerIP: answerIP}
	go s.serve()
	t.Cleanup(func() { ln.Close() })
	return s
}

func (s *fakeDNSServer) addr() string { return s.ln.Addr().String() }

func (s *fakeDNSServer) queryCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queries
}

func (s *fakeDNSServer) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn)
	}
}

func (s *fakeDNSServer) handleConn(conn net.Conn) {
	defer conn.Close()
	for {
		var lenBuf [2]byte
		if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
			return
		}
		n := int(lenBuf[0])<<8 | int(lenBuf[1])
		if n <= 0 || n > 2048 {
			return
		}
		q := make([]byte, n)
		if _, err := io.ReadFull(conn, q); err != nil {
			return
		}
		s.mu.Lock()
		s.queries++
		s.mu.Unlock()
		resp := s.response(q)
		if resp == nil {
			return
		}
		out := make([]byte, 2, len(resp)+2)
		out[0] = byte(len(resp) >> 8)
		out[1] = byte(len(resp))
		out = append(out, resp...)
		if _, err := conn.Write(out); err != nil {
			return
		}
	}
}

func (s *fakeDNSServer) response(q []byte) []byte {
	if len(q) < 12 {
		return nil
	}
	// Find the end of the question section: labels, then QTYPE+QCLASS.
	off := 12
	for {
		if off >= len(q) {
			return nil
		}
		l := int(q[off])
		off++
		if l == 0 {
			break
		}
		off += l
	}
	off += 4 // QTYPE + QCLASS
	if off > len(q) {
		return nil
	}
	question := q[12:off]

	resp := make([]byte, 0, off+16)
	resp = append(resp, q[0], q[1]) // id
	flags := uint16(0x8180)
	if s.answerIP == "" {
		flags = 0x8183 // NXDOMAIN
	}
	resp = append(resp, byte(flags>>8), byte(flags))
	resp = append(resp, 0, 1) // QDCOUNT
	if s.answerIP == "" {
		resp = append(resp, 0, 0) // ANCOUNT
	} else {
		resp = append(resp, 0, 1) // ANCOUNT
	}
	resp = append(resp, 0, 0, 0, 0) // NSCOUNT, ARCOUNT
	resp = append(resp, question...)
	if s.answerIP != "" {
		ip := net.ParseIP(s.answerIP).To4()
		if ip == nil {
			return nil
		}
		resp = append(resp, 0xc0, 0x0c)  // NAME: pointer to question
		resp = append(resp, 0, 1)        // TYPE A
		resp = append(resp, 0, 1)        // CLASS IN
		resp = append(resp, 0, 0, 0, 60) // TTL
		resp = append(resp, 0, 4)        // RDLENGTH
		resp = append(resp, ip...)
	}
	return resp
}

// stubDialer records the address it was asked to dial and returns a net.Pipe end.
type stubDialer struct {
	mu       sync.Mutex
	addrs    []string
	pipeEnds []net.Conn
}

func (d *stubDialer) dial(ctx context.Context, network, address string) (net.Conn, error) {
	d.mu.Lock()
	d.addrs = append(d.addrs, address)
	d.mu.Unlock()
	c1, c2 := net.Pipe()
	d.mu.Lock()
	d.pipeEnds = append(d.pipeEnds, c1, c2)
	d.mu.Unlock()
	return c1, nil
}

func (d *stubDialer) lastAddr() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.addrs) == 0 {
		return ""
	}
	return d.addrs[len(d.addrs)-1]
}

func (d *stubDialer) closeAll() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.pipeEnds {
		_ = c.Close()
	}
}

func overrideDNSServers(t *testing.T, servers []string) {
	t.Helper()
	old := publicDNSServers
	publicDNSServers = servers
	brandDNSCacheMu.Lock()
	brandDNSCache = map[string]brandDNSCacheEntry{}
	brandDNSCacheMu.Unlock()
	t.Cleanup(func() {
		publicDNSServers = old
		brandDNSCacheMu.Lock()
		brandDNSCache = map[string]brandDNSCacheEntry{}
		brandDNSCacheMu.Unlock()
	})
}

func TestDialContext_PinsValidAnswer(t *testing.T) {
	srv := newFakeDNSServer(t, "93.184.216.34")
	overrideDNSServers(t, []string{srv.addr()})
	stub := &stubDialer{}
	defer stub.closeAll()

	dial := DialContext(stub.dial)
	conn, err := dial(context.Background(), "tcp", "www.codebuddy.ai:443")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()
	if got := stub.lastAddr(); got != "93.184.216.34:443" {
		t.Errorf("dialled %q, want pinned 93.184.216.34:443", got)
	}
	if n := srv.queryCount(); n != 1 {
		t.Errorf("DNS queries = %d, want 1", n)
	}

	// A second dial reuses the cache: no further query.
	conn2, err := dial(context.Background(), "tcp", "www.codebuddy.ai:443")
	if err != nil {
		t.Fatalf("second dial: %v", err)
	}
	_ = conn2.Close()
	if n := srv.queryCount(); n != 1 {
		t.Errorf("DNS queries after cached dial = %d, want 1", n)
	}
}

func TestDialContext_RefusesBlackholeAnswer(t *testing.T) {
	srv := newFakeDNSServer(t, "0.0.0.1")
	overrideDNSServers(t, []string{srv.addr()})
	stub := &stubDialer{}
	defer stub.closeAll()

	dial := DialContext(stub.dial)
	conn, err := dial(context.Background(), "tcp", "www.codebuddy.ai:443")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()
	if got := stub.lastAddr(); got != "www.codebuddy.ai:443" {
		t.Errorf("dialled %q, want fallback to original www.codebuddy.ai:443", got)
	}
}

func TestDialContext_FallsBackWhenResolverDead(t *testing.T) {
	// A closed TCP port: the dial is refused fast instead of hanging.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	dead := ln.Addr().String()
	_ = ln.Close()

	overrideDNSServers(t, []string{dead})
	stub := &stubDialer{}
	defer stub.closeAll()

	dial := DialContext(stub.dial)
	conn, err := dial(context.Background(), "tcp", "www.workbuddy.ai:443")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()
	if got := stub.lastAddr(); got != "www.workbuddy.ai:443" {
		t.Errorf("dialled %q, want fallback to original www.workbuddy.ai:443", got)
	}
}

func TestDialContext_FallsBackOnNXDOMAIN(t *testing.T) {
	srv := newFakeDNSServer(t, "") // NXDOMAIN
	overrideDNSServers(t, []string{srv.addr()})
	stub := &stubDialer{}
	defer stub.closeAll()

	dial := DialContext(stub.dial)
	conn, err := dial(context.Background(), "tcp", "www.codebuddy.ai:443")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()
	if got := stub.lastAddr(); got != "www.codebuddy.ai:443" {
		t.Errorf("dialled %q, want fallback to original www.codebuddy.ai:443", got)
	}
}

func TestDialContext_NonBrandHostSkipsDNS(t *testing.T) {
	srv := newFakeDNSServer(t, "93.184.216.34")
	overrideDNSServers(t, []string{srv.addr()})
	stub := &stubDialer{}
	defer stub.closeAll()

	dial := DialContext(stub.dial)
	conn, err := dial(context.Background(), "tcp", "api.openai.com:443")
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = conn.Close()
	if got := stub.lastAddr(); got != "api.openai.com:443" {
		t.Errorf("dialled %q, want untouched api.openai.com:443", got)
	}
	if n := srv.queryCount(); n != 0 {
		t.Errorf("DNS queries = %d, want 0 for a non-brand host", n)
	}
}

func TestDialContext_NilBaseUsesDefaultDialer(t *testing.T) {
	// No stub: the wrapper must not panic with a nil base.
	dial := DialContext(nil)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = dial(ctx, "tcp", "api.openai.com:443")
}

func TestWrapTransport_PinsBrandHost(t *testing.T) {
	srv := newFakeDNSServer(t, "93.184.216.34")
	overrideDNSServers(t, []string{srv.addr()})
	stub := &stubDialer{}
	defer stub.closeAll()

	orig := &http.Transport{DialContext: stub.dial}
	wrapped := WrapTransport(orig)
	if wrapped == orig {
		t.Fatal("WrapTransport must return a clone, not the original")
	}
	conn, err := wrapped.DialContext(context.Background(), "tcp", "www.codebuddy.ai:443")
	if err != nil {
		t.Fatalf("wrapped dial: %v", err)
	}
	_ = conn.Close()
	if got := stub.lastAddr(); got != "93.184.216.34:443" {
		t.Errorf("wrapped transport dialled %q, want pinned 93.184.216.34:443", got)
	}
	// The original still dials the hostname itself.
	conn2, err := orig.DialContext(context.Background(), "tcp", "www.codebuddy.ai:443")
	if err != nil {
		t.Fatalf("original dial: %v", err)
	}
	_ = conn2.Close()
	if got := stub.lastAddr(); got != "www.codebuddy.ai:443" {
		t.Errorf("original transport dialled %q, want untouched www.codebuddy.ai:443", got)
	}
}

func TestWrapTransport_Nil(t *testing.T) {
	if got := WrapTransport(nil); got != nil {
		t.Errorf("WrapTransport(nil) = %v, want nil", got)
	}
}
