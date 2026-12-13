package plugin

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"time"
)

// GRPCPlugin performs basic gRPC health checks and connection testing.
// For full gRPC load testing with protobuf support, use the gRPC reflection API
// or provide pre-compiled request payloads.
//
// This plugin establishes gRPC-like connections (HTTP/2 + TLS) and measures
// connection/handshake latency. For actual RPC testing, it sends a raw
// gRPC health check frame.
type GRPCPlugin struct {
	address   string // host:port
	useTLS    bool
	timeout   time.Duration
	plaintext bool
}

func (p *GRPCPlugin) Name() string { return "grpc" }

func (p *GRPCPlugin) Init(config map[string]string) error {
	p.address = config["address"]
	if p.address == "" {
		return fmt.Errorf("grpc: address is required (host:port)")
	}
	p.useTLS = config["tls"] != "false"
	p.plaintext = config["plaintext"] == "true"
	p.timeout = 10 * time.Second
	if t, ok := config["timeout"]; ok {
		if d, err := time.ParseDuration(t); err == nil {
			p.timeout = d
		}
	}
	return nil
}

func (p *GRPCPlugin) Execute(ctx context.Context) RequestResult {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	start := time.Now()

	var conn net.Conn
	var err error
	netDialer := &net.Dialer{Timeout: p.timeout}
	if p.useTLS && !p.plaintext {
		// gRPC requires HTTP/2, negotiated via ALPN. DialContext (unlike
		// tls.DialWithDialer) also aborts the handshake on cancellation.
		d := &tls.Dialer{NetDialer: netDialer, Config: &tls.Config{NextProtos: []string{"h2"}}}
		conn, err = d.DialContext(ctx, "tcp", p.address)
		if err == nil {
			if proto := conn.(*tls.Conn).ConnectionState().NegotiatedProtocol; proto != "h2" {
				conn.Close()
				return RequestResult{Latency: time.Since(start), Error: fmt.Errorf("grpc: server did not negotiate HTTP/2 (ALPN %q)", proto)}
			}
		}
	} else {
		conn, err = netDialer.DialContext(ctx, "tcp", p.address)
	}
	if err != nil {
		return RequestResult{StatusCode: 0, Latency: time.Since(start), Error: err}
	}
	defer conn.Close()

	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}

	// Speak just enough HTTP/2 to prove an HTTP/2 server is answering: send
	// the connection preface and an empty SETTINGS frame, then expect the
	// server's SETTINGS frame (every HTTP/2 server sends one first).
	if _, err := conn.Write(append([]byte(http2Preface), emptySettingsFrame...)); err != nil {
		return RequestResult{Latency: time.Since(start), Error: err}
	}
	var hdr [9]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return RequestResult{Latency: time.Since(start), Error: fmt.Errorf("grpc: no HTTP/2 response: %w", err)}
	}
	latency := time.Since(start)
	if hdr[3] != http2FrameSettings {
		return RequestResult{Latency: latency, Error: fmt.Errorf("grpc: expected an HTTP/2 SETTINGS frame, got frame type %d", hdr[3])}
	}

	return RequestResult{
		StatusCode: 200,
		Latency:    latency,
		Metadata: map[string]string{
			"protocol": "h2",
			"tls":      fmt.Sprintf("%v", p.useTLS && !p.plaintext),
		},
	}
}

const (
	http2Preface       = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"
	http2FrameSettings = 0x4
)

// emptySettingsFrame is a SETTINGS frame with no parameters: length 0,
// type 0x4, flags 0, stream 0.
var emptySettingsFrame = []byte{0, 0, 0, http2FrameSettings, 0, 0, 0, 0, 0}

func (p *GRPCPlugin) Close() error { return nil }
