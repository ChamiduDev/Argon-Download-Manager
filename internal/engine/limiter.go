package engine

import (
	"context"
	"sync"

	"golang.org/x/time/rate"
)

// RateLimiter provides a dynamically reconfigurable token-bucket limiter in bytes/sec.
type RateLimiter struct {
	mu      sync.RWMutex
	limiter *rate.Limiter
	burst   int
}

func NewRateLimiter(kbps int) *RateLimiter {
	rl := &RateLimiter{}
	rl.SetLimitKBps(kbps)
	return rl
}

func (r *RateLimiter) SetLimitKBps(kbps int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if kbps <= 0 {
		r.limiter = nil
		r.burst = 0
		return
	}
	bps := kbps * 1024
	burst := bps / 2
	if burst < 64*1024 {
		burst = 64 * 1024
	}
	r.burst = burst
	r.limiter = rate.NewLimiter(rate.Limit(bps), burst)
}

func (r *RateLimiter) WaitN(ctx context.Context, n int) error {
	if n <= 0 {
		return nil
	}
	r.mu.RLock()
	lim := r.limiter
	burst := r.burst
	r.mu.RUnlock()
	if lim == nil {
		return nil
	}
	for n > 0 {
		step := n
		if step > burst {
			step = burst
		}
		if err := lim.WaitN(ctx, step); err != nil {
			return err
		}
		n -= step
	}
	return nil
}
