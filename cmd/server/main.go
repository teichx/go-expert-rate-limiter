package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/teichx/go-expert-rate-limiter/internal/limiter"
	"github.com/teichx/go-expert-rate-limiter/internal/middleware"
	"github.com/teichx/go-expert-rate-limiter/internal/storage"
)

func main() {
	_ = godotenv.Load()

	store := storage.NewRedisStorage(
		os.Getenv("REDIS_ADDR"),
		os.Getenv("REDIS_PASSWORD"),
		getIntEnvVar("REDIS_DB"),
	)

	cfg := limiter.Config{
		IPLimit:       getIntEnvVar("RATE_LIMIT_IP"),
		TokenLimit:    getIntEnvVar("RATE_LIMIT_TOKEN"),
		BlockDuration: time.Duration(getIntEnvVar("BLOCK_DURATION_SECONDS")) * time.Second,
		TokenLimits:   parseTokenLimits(os.Getenv("TOKEN_LIMITS")),
	}

	rateLimiter := limiter.NewLimiter(store, cfg)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "OK")
	})

	handler := middleware.RateLimit(rateLimiter)(mux)

	addr := ":8080"
	log.Printf("server listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, handler))
}

func getIntEnvVar(key string) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	panic(fmt.Sprintf("environment variable %s is required", key))
}

func parseTokenLimits(s string) map[string]int {
	result := make(map[string]int)
	if s == "" {
		return result
	}
	for _, pair := range strings.Split(s, ",") {
		parts := strings.SplitN(strings.TrimSpace(pair), ":", 2)
		if len(parts) != 2 {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			continue
		}
		result[strings.TrimSpace(parts[0])] = n
	}
	return result
}
