package test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type TokenBucket struct {
	capacity int
	tokens   float64
	rate     float64
	lastTime time.Time
	mtx      sync.Mutex
}

func NewTokenBucket(capacity int, rate float64) *TokenBucket {
	return &TokenBucket{
		capacity: capacity,
		rate:     rate,
		lastTime: time.Now(),
		tokens:   float64(capacity),
	}
}
func (tb *TokenBucket) Allow() bool {
	tb.mtx.Lock()
	defer tb.mtx.Unlock()
	now := time.Now()
	elasped := now.Sub(tb.lastTime).Seconds()
	tb.lastTime = now
	tb.tokens += elasped * tb.rate
	if tb.tokens > float64(tb.capacity) {
		tb.tokens = float64(tb.capacity)
	}
	if tb.tokens >= 1 {
		tb.tokens -= 1
		return true
	}
	return false
}
func TestTokenBucket(t *testing.T) {
	tb := NewTokenBucket(10, 3)
	passCount := int64(0)
	wg := sync.WaitGroup{}

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			if tb.Allow() {
				atomic.AddInt64(&passCount, 1)
			}
			wg.Done()
		}()
	}
	wg.Wait()
	t.Logf("pass count: %d", passCount)
}
