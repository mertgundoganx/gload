package plugin

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/coder/websocket"
)

func TestGRPCPluginRequiresHTTP2(t *testing.T) {
	// An HTTP/2 (h2c) server passes.
	h2 := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	h2.Config.Protocols = new(http.Protocols)
	h2.Config.Protocols.SetUnencryptedHTTP2(true)
	h2.Start()
	defer h2.Close()

	p := &GRPCPlugin{}
	if err := p.Init(map[string]string{"address": h2.Listener.Addr().String(), "plaintext": "true"}); err != nil {
		t.Fatal(err)
	}
	if res := p.Execute(context.Background()); res.Error != nil || res.StatusCode != 200 {
		t.Fatalf("h2c server: %+v", res)
	}

	// A plain TCP listener that answers with garbage does not.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			c.Close()
		}
	}()
	p2 := &GRPCPlugin{}
	_ = p2.Init(map[string]string{"address": ln.Addr().String(), "plaintext": "true"})
	if res := p2.Execute(context.Background()); res.Error == nil {
		t.Error("a non-HTTP/2 server was reported as a successful gRPC call")
	}
}

func TestGraphQLPluginRejectsInvalidVariables(t *testing.T) {
	p := &GraphQLPlugin{}
	err := p.Init(map[string]string{"url": "http://127.0.0.1:1", "query": "{ a }", "variables": "{not json"})
	if err == nil || !strings.Contains(err.Error(), "variables") {
		t.Errorf("Init error = %v, want an invalid-variables error", err)
	}
}

func TestWebSocketPluginConnectionPerWorker(t *testing.T) {
	var mu sync.Mutex
	conns := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		mu.Lock()
		conns++
		mu.Unlock()
		ctx := context.Background()
		for {
			typ, msg, err := c.Read(ctx)
			if err != nil {
				return
			}
			if err := c.Write(ctx, typ, msg); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	p := &WebSocketPlugin{}
	if err := p.Init(map[string]string{"url": "ws" + strings.TrimPrefix(srv.URL, "http")}); err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if res := p.Execute(context.Background()); res.Error != nil {
					t.Errorf("execute: %v", res.Error)
					return
				}
			}
		}()
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	// Connections are reused: at most one per concurrent worker.
	if conns < 1 || conns > 4 {
		t.Errorf("server saw %d connections for 4 workers x 20 messages, want 1..4", conns)
	}
}
