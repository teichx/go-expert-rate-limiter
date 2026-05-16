package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/teichx/go-expert-rate-limiter/internal/limiter"
	"github.com/teichx/go-expert-rate-limiter/internal/middleware"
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

func newHandler(ipLimit, tokenLimit int) http.Handler {
	return newHandlerWithConfig(limiter.Config{
		IPLimit:       ipLimit,
		TokenLimit:    tokenLimit,
		BlockDuration: time.Minute,
	})
}

func newHandlerWithConfig(cfg limiter.Config) http.Handler {
	rl := limiter.NewLimiter(newStorage(), cfg)
	return middleware.RateLimit(rl)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func doRequest(handler http.Handler, ip, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = ip + ":9999"
	if token != "" {
		req.Header.Set("API_KEY", token)
	}
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestMiddleware_AllowsUnderLimit(t *testing.T) {
	h := newHandler(5, 10)
	rr := doRequest(h, "1.2.3.4", "")
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

func TestMiddleware_Returns429WhenBlocked(t *testing.T) {
	h := newHandler(2, 10)

	doRequest(h, "2.2.2.2", "")
	doRequest(h, "2.2.2.2", "")

	rr := doRequest(h, "2.2.2.2", "")
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429, got %d", rr.Code)
	}
	if body := strings.TrimSpace(rr.Body.String()); body != middleware.BlockMessage {
		t.Errorf("unexpected body: %q", body)
	}
}

func TestMiddleware_TokenPrecedenceOverIP(t *testing.T) {
	h := newHandler(2, 10)
	ip := "3.3.3.3"
	token := "vip-token"

	for i := 1; i <= 10; i++ {
		rr := doRequest(h, ip, token)
		if rr.Code != http.StatusOK {
			t.Fatalf("token request %d: expected 200, got %d", i, rr.Code)
		}
	}

	rr := doRequest(h, ip, token)
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 on 11th token request, got %d", rr.Code)
	}
}

func TestMiddleware_TokenLimits_SpecificHigherThanDefault(t *testing.T) {
	h := newHandlerWithConfig(limiter.Config{
		IPLimit:       5,
		TokenLimit:    5,
		BlockDuration: time.Minute,
		TokenLimits:   map[string]int{"vip": 20},
	})

	for i := 1; i <= 20; i++ {
		rr := doRequest(h, "30.0.0.1", "vip")
		if rr.Code != http.StatusOK {
			t.Fatalf("vip request %d: expected 200, got %d (specific limit=20, default=5)", i, rr.Code)
		}
	}

	rr := doRequest(h, "30.0.0.1", "vip")
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 on 21st vip request, got %d", rr.Code)
	}
}

func TestMiddleware_TokenLimits_UnknownTokenFallsBackToDefault(t *testing.T) {
	h := newHandlerWithConfig(limiter.Config{
		IPLimit:       2,
		TokenLimit:    7,
		BlockDuration: time.Minute,
		TokenLimits:   map[string]int{"other": 1},
	})

	for i := 1; i <= 7; i++ {
		rr := doRequest(h, "31.0.0.1", "unknown-token")
		if rr.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d (should fall back to TokenLimit=7)", i, rr.Code)
		}
	}

	rr := doRequest(h, "31.0.0.1", "unknown-token")
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 on 8th request, got %d", rr.Code)
	}
}

func TestMiddleware_TokenLimits_TokensAreIsolated(t *testing.T) {
	h := newHandlerWithConfig(limiter.Config{
		IPLimit:       100,
		TokenLimit:    100,
		BlockDuration: time.Minute,
		TokenLimits:   map[string]int{"token-a": 3, "token-b": 6},
	})

	for i := 0; i < 3; i++ {
		doRequest(h, "32.0.0.1", "token-a")
	}
	if rr := doRequest(h, "32.0.0.1", "token-a"); rr.Code != http.StatusTooManyRequests {
		t.Fatalf("token-a should be blocked after 3 requests, got %d", rr.Code)
	}

	for i := 1; i <= 6; i++ {
		rr := doRequest(h, "32.0.0.1", "token-b")
		if rr.Code != http.StatusOK {
			t.Fatalf("token-b request %d: expected 200, got %d (token-a block must not affect token-b)", i, rr.Code)
		}
	}
}

func TestMiddleware_TokenLimits_SpecificOverridesIPLimit(t *testing.T) {
	h := newHandlerWithConfig(limiter.Config{
		IPLimit:       2,
		TokenLimit:    2,
		BlockDuration: time.Minute,
		TokenLimits:   map[string]int{"elevated": 8},
	})

	for i := 1; i <= 8; i++ {
		rr := doRequest(h, "33.0.0.1", "elevated")
		if rr.Code != http.StatusOK {
			t.Fatalf("elevated request %d: expected 200, got %d (specific=8, ip=2, default token=2)", i, rr.Code)
		}
	}

	rr := doRequest(h, "33.0.0.1", "elevated")
	if rr.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 on 9th elevated request, got %d", rr.Code)
	}
}

func TestMiddleware_XForwardedForUsed(t *testing.T) {
	h := newHandler(1, 10)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Forwarded-For", "9.9.9.9")

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("first request should be OK")
	}

	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req)
	if rr2.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429 for repeated X-Forwarded-For IP, got %d", rr2.Code)
	}
}
