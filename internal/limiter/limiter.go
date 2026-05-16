package limiter

import (
	"context"
	"time"

	"github.com/teichx/go-expert-rate-limiter/internal/storage"
)

type Config struct {
	IPLimit       int
	TokenLimit    int
	BlockDuration time.Duration
	TokenLimits   map[string]int
}

type RateLimiter struct {
	store  storage.Storage
	config Config
}

func NewLimiter(s storage.Storage, cfg Config) *RateLimiter {
	if cfg.TokenLimits == nil {
		cfg.TokenLimits = make(map[string]int)
	}
	return &RateLimiter{store: s, config: cfg}
}

func (rl *RateLimiter) Allow(ctx context.Context, ip, token string) (bool, error) {
	if token != "" {
		return rl.checkLimit(ctx, "token:"+token, rl.tokenLimit(token))
	}
	return rl.checkLimit(ctx, "ip:"+ip, rl.config.IPLimit)
}

func (rl *RateLimiter) tokenLimit(token string) int {
	if limit, ok := rl.config.TokenLimits[token]; ok {
		return limit
	}
	return rl.config.TokenLimit
}

func (rl *RateLimiter) checkLimit(ctx context.Context, key string, limit int) (bool, error) {
	blocked, err := rl.store.IsBlocked(ctx, key)
	if err != nil {
		return false, err
	}
	if blocked {
		return false, nil
	}

	count, err := rl.store.Increment(ctx, key, time.Second)
	if err != nil {
		return false, err
	}

	if count > int64(limit) {
		_ = rl.store.Block(ctx, key, rl.config.BlockDuration)
		_ = rl.store.Reset(ctx, key)
		return false, nil
	}

	return true, nil
}
