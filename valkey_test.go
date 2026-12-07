package valkey

import (
	"context"
	"crypto/rand"
	"net"
	"os"
	"testing"
	"time"

	rl "github.com/go-hypercube/go-hypercube/ratelimiter"
	"github.com/go-hypercube/go-hypercube/ratelimiter/ratelimitertest"
	"github.com/valkey-io/valkey-go"
)

// TestIntegration checks shared budgets through independent service clients.
func TestIntegration(t *testing.T) {
	addr := os.Getenv("VALKEY_ADDR")
	if addr == "" {
		t.Skip("set VALKEY_ADDR for real-server integration")
	}
	open := func() valkey.Client {
		t.Helper()
		client, err := valkey.NewClient(valkey.ClientOption{InitAddress: []string{addr}, Dialer: net.Dialer{Timeout: 5 * time.Second}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err = client.Do(ctx, client.B().Ping().Build()).Error(); err != nil {
			t.Fatalf("Valkey readiness: %v", err)
		}
		return client
	}
	first, second := open(), open()
	ratelimitertest.Run(t, func(t *testing.T, p rl.Policy) (rl.Limiter, rl.Limiter) {
		t.Helper()
		namespace := "test:" + rand.Text()
		l, err := New(first, p, namespace)
		if err != nil {
			t.Fatal(err)
		}
		other, err := New(second, p, namespace)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var cursor uint64
			for {
				page, err := first.Do(ctx, first.B().Scan().Cursor(cursor).Match("hypercube:ratelimiter:{"+l.scope+":*}").Count(100).Build()).AsScanEntry()
				if err != nil {
					t.Errorf("scan test namespace: %v", err)
					return
				}
				for _, key := range page.Elements {
					if err = first.Do(ctx, first.B().Del().Key(key).Build()).Error(); err != nil {
						t.Errorf("cleanup test key: %v", err)
					}
				}
				cursor = page.Cursor
				if cursor == 0 {
					break
				}
			}
		})
		return l, other
	})
}
