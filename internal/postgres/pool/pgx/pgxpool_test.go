package core_pgx_pool

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

func TestNewPoolBoundsStartupWhenPostgresDoesNotReply(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for fake postgres: %v", err)
	}

	// Accept TCP connections without answering the PostgreSQL startup message.
	// A reachable socket with an unresponsive server must obey the same timeout
	// as an unavailable database.
	var mu sync.Mutex
	var connections []net.Conn
	accepted := make(chan struct{})
	stopped := make(chan struct{})
	var first sync.Once
	go func() {
		defer close(stopped)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			connections = append(connections, conn)
			mu.Unlock()
			first.Do(func() { close(accepted) })
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-stopped
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range connections {
			_ = conn.Close()
		}
	})

	// The caller's longer deadline also bounds this test if the configured
	// startup timeout regresses, while still letting us detect that regression.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	pool, err := NewPool(ctx, Config{
		Host: host, Port: port, User: "startup_test", Password: "unused",
		Database: "startup_test", SSLMode: "disable", Timeout: 100 * time.Millisecond,
	})
	elapsed := time.Since(started)
	if pool != nil {
		pool.Close()
		t.Fatal("unresponsive postgres unexpectedly returned a pool")
	}
	if err == nil {
		t.Fatal("unresponsive postgres unexpectedly connected")
	}
	select {
	case <-accepted:
	default:
		t.Fatalf("connection failed before reaching fake postgres: %v", err)
	}
	if elapsed > time.Second {
		t.Fatalf("startup ignored 100ms database timeout: elapsed=%s, error=%v", elapsed, err)
	}
}
