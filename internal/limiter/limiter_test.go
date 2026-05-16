package limiter_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/teichx/go-expert-rate-limiter/internal/limiter"
	"github.com/teichx/go-expert-rate-limiter/internal/storage"
)

func testRedisAddr() string {
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		return addr
	}
	return "localhost:6379"
}

func TestMain(m *testing.M) {
	s := storage.NewRedisStorage(testRedisAddr(), "", 1)
	s.FlushDB(context.Background())
	os.Exit(m.Run())
}

func newStorage() storage.Storage {
	return storage.NewRedisStorage(testRedisAddr(), "", 1)
}

func newLimiter(ipLimit, tokenLimit int) *limiter.RateLimiter {
	return limiter.NewLimiter(newStorage(), limiter.Config{
		IPLimit:       ipLimit,
		TokenLimit:    tokenLimit,
		BlockDuration: 5 * time.Minute,
	})
}

func TestIPLimit_AllowsUpToLimit(t *testing.T) {
	rl := newLimiter(3, 10)
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		ok, err := rl.Allow(ctx, "1.2.3.4", "")
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("request %d should be allowed (limit=3)", i)
		}
	}
}

func TestIPLimit_BlocksAfterLimit(t *testing.T) {
	rl := newLimiter(3, 10)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		rl.Allow(ctx, "1.2.3.5", "") //nolint
	}

	ok, err := rl.Allow(ctx, "1.2.3.5", "")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("4th request should be blocked")
	}
}

func TestTokenPrecedenceOverIP(t *testing.T) {
	rl := newLimiter(3, 10)
	ctx := context.Background()

	for i := 1; i <= 10; i++ {
		ok, err := rl.Allow(ctx, "1.2.3.6", "my-token")
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("token request %d should be allowed (token limit=10, ip limit=3)", i)
		}
	}

	ok, err := rl.Allow(ctx, "1.2.3.6", "my-token")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("11th token request should be blocked")
	}
}

func TestSpecificTokenLimit(t *testing.T) {
	rl := limiter.NewLimiter(newStorage(), limiter.Config{
		IPLimit:       10,
		TokenLimit:    10,
		BlockDuration: 5 * time.Minute,
		TokenLimits:   map[string]int{"restricted": 2},
	})
	ctx := context.Background()

	for i := 1; i <= 2; i++ {
		ok, _ := rl.Allow(ctx, "1.1.1.1", "restricted")
		if !ok {
			t.Fatalf("request %d should be allowed (specific limit=2)", i)
		}
	}

	ok, _ := rl.Allow(ctx, "1.1.1.1", "restricted")
	if ok {
		t.Fatal("3rd request with restricted token should be blocked")
	}
}

func TestBlockExpires(t *testing.T) {
	rl := limiter.NewLimiter(newStorage(), limiter.Config{
		IPLimit:       1,
		TokenLimit:    10,
		BlockDuration: 100 * time.Millisecond,
	})
	ctx := context.Background()

	rl.Allow(ctx, "5.5.5.5", "") //nolint
	ok, _ := rl.Allow(ctx, "5.5.5.5", "")
	if ok {
		t.Fatal("second request should be blocked")
	}

	time.Sleep(200 * time.Millisecond)

	ok, _ = rl.Allow(ctx, "5.5.5.5", "")
	if !ok {
		t.Fatal("should be allowed after block expires")
	}
}

func TestTokenLimits_SpecificHigherThanDefault(t *testing.T) {
	rl := limiter.NewLimiter(newStorage(), limiter.Config{
		IPLimit:       5,
		TokenLimit:    5,
		BlockDuration: 5 * time.Minute,
		TokenLimits:   map[string]int{"vip": 20},
	})
	ctx := context.Background()

	for i := 1; i <= 20; i++ {
		ok, err := rl.Allow(ctx, "20.0.0.1", "vip")
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("vip request %d should be allowed (specific limit=20, default=5)", i)
		}
	}

	ok, _ := rl.Allow(ctx, "20.0.0.1", "vip")
	if ok {
		t.Fatal("21st vip request should be blocked")
	}
}

func TestTokenLimits_UnknownTokenFallsBackToDefault(t *testing.T) {
	rl := limiter.NewLimiter(newStorage(), limiter.Config{
		IPLimit:       2,
		TokenLimit:    7,
		BlockDuration: 5 * time.Minute,
		TokenLimits:   map[string]int{"other": 1},
	})
	ctx := context.Background()

	for i := 1; i <= 7; i++ {
		ok, err := rl.Allow(ctx, "21.0.0.1", "unknown-token")
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("request %d should be allowed (falls back to TokenLimit=7)", i)
		}
	}

	ok, _ := rl.Allow(ctx, "21.0.0.1", "unknown-token")
	if ok {
		t.Fatal("8th request should be blocked (exceeded TokenLimit=7)")
	}
}

func TestTokenLimits_TokensAreIsolated(t *testing.T) {
	rl := limiter.NewLimiter(newStorage(), limiter.Config{
		IPLimit:       100,
		TokenLimit:    100,
		BlockDuration: 5 * time.Minute,
		TokenLimits:   map[string]int{"token-a": 3, "token-b": 6},
	})
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		rl.Allow(ctx, "22.0.0.1", "token-a")
	}
	okA, _ := rl.Allow(ctx, "22.0.0.1", "token-a")
	if okA {
		t.Fatal("token-a should be blocked after 3 requests")
	}

	for i := 1; i <= 6; i++ {
		ok, _ := rl.Allow(ctx, "22.0.0.1", "token-b")
		if !ok {
			t.Fatalf("token-b request %d should be allowed (limit=6, token-a block must not affect it)", i)
		}
	}
}

func TestTokenLimits_SpecificOverridesIPLimit(t *testing.T) {
	rl := limiter.NewLimiter(newStorage(), limiter.Config{
		IPLimit:       2,
		TokenLimit:    2,
		BlockDuration: 5 * time.Minute,
		TokenLimits:   map[string]int{"elevated": 8},
	})
	ctx := context.Background()

	for i := 1; i <= 8; i++ {
		ok, err := rl.Allow(ctx, "23.0.0.1", "elevated")
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Fatalf("elevated request %d should be allowed (specific=8, ip=2, default token=2)", i)
		}
	}

	ok, _ := rl.Allow(ctx, "23.0.0.1", "elevated")
	if ok {
		t.Fatal("9th elevated request should be blocked")
	}
}

func TestIPsAreIsolated(t *testing.T) {
	rl := newLimiter(2, 10)
	ctx := context.Background()

	rl.Allow(ctx, "10.0.0.1", "")
	rl.Allow(ctx, "10.0.0.1", "")
	rl.Allow(ctx, "10.0.0.1", "")

	ok, _ := rl.Allow(ctx, "10.0.0.2", "")
	if !ok {
		t.Fatal("different IP should not be affected by another IP's block")
	}
}
