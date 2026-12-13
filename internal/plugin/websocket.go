package plugin

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// WebSocketPlugin tests WebSocket endpoints with configurable message patterns.
//
// Each in-flight Execute uses its own connection, taken from an idle pool (or
// freshly dialled) and returned afterwards, so N concurrent workers hold N
// connections and a reply is always read by the worker that sent the message.
type WebSocketPlugin struct {
	url            string
	message        string // message to send on each Execute
	expectResponse bool
	timeout        time.Duration

	mu     sync.Mutex
	idle   []*websocket.Conn
	closed bool
}

func (p *WebSocketPlugin) Name() string { return "websocket" }

func (p *WebSocketPlugin) Init(config map[string]string) error {
	p.url = config["url"]
	if p.url == "" {
		return fmt.Errorf("websocket: url is required")
	}
	p.message = config["message"]
	if p.message == "" {
		p.message = "ping"
	}
	p.expectResponse = config["expect_response"] != "false"
	p.timeout = 10 * time.Second
	if t, ok := config["timeout"]; ok {
		if d, err := time.ParseDuration(t); err == nil {
			p.timeout = d
		}
	}
	return nil
}

// get returns an idle connection, or nil if a new one must be dialled.
func (p *WebSocketPlugin) get() *websocket.Conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(p.idle); n > 0 {
		c := p.idle[n-1]
		p.idle = p.idle[:n-1]
		return c
	}
	return nil
}

// put returns a healthy connection to the pool (or closes it after Close).
func (p *WebSocketPlugin) put(c *websocket.Conn) {
	p.mu.Lock()
	if !p.closed {
		p.idle = append(p.idle, c)
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	c.Close(websocket.StatusNormalClosure, "done")
}

func (p *WebSocketPlugin) Execute(ctx context.Context) RequestResult {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	start := time.Now()

	conn := p.get()
	if conn == nil {
		var err error
		conn, _, err = websocket.Dial(ctx, p.url, nil)
		if err != nil {
			return RequestResult{StatusCode: 0, Latency: time.Since(start), Error: err}
		}
	}

	if err := conn.Write(ctx, websocket.MessageText, []byte(p.message)); err != nil {
		conn.CloseNow() // broken: never reuse it
		return RequestResult{StatusCode: 0, Latency: time.Since(start), Error: err}
	}

	if p.expectResponse {
		if _, _, err := conn.Read(ctx); err != nil {
			conn.CloseNow()
			return RequestResult{StatusCode: 0, Latency: time.Since(start), Error: err}
		}
	}

	latency := time.Since(start)
	p.put(conn)
	return RequestResult{StatusCode: 200, Latency: latency}
}

func (p *WebSocketPlugin) Close() error {
	p.mu.Lock()
	idle := p.idle
	p.idle, p.closed = nil, true
	p.mu.Unlock()
	for _, c := range idle {
		c.Close(websocket.StatusNormalClosure, "done")
	}
	return nil
}
