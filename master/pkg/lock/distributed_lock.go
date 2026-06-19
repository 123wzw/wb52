package lock

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
)

type DistributedLock struct {
	client     *redis.Client
	key        string
	value      string
	expiration time.Duration
	mu         sync.Mutex
	stopRenew  chan struct{}
	isHeld     bool
}

func New(client *redis.Client, key string, value string, expiration time.Duration) *DistributedLock {
	return &DistributedLock{
		client:     client,
		key:        key,
		value:      value,
		expiration: expiration,
		stopRenew:  make(chan struct{}),
	}
}

func (l *DistributedLock) TryAcquire(ctx context.Context) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.isHeld {
		return true, nil
	}

	ok, err := l.client.SetNX(ctx, l.key, l.value, l.expiration).Result()
	if err != nil {
		return false, fmt.Errorf("try acquire lock: %w", err)
	}

	if ok {
		l.isHeld = true
		go l.startAutoRenew()
	}

	return ok, nil
}

func (l *DistributedLock) Acquire(ctx context.Context, retryInterval time.Duration, maxRetries int) (bool, error) {
	for i := 0; i < maxRetries; i++ {
		ok, err := l.TryAcquire(ctx)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(retryInterval):
		}
	}
	return false, nil
}

func (l *DistributedLock) Release(ctx context.Context) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.isHeld {
		return false, nil
	}

	close(l.stopRenew)

	script := `
		if redis.call("GET", KEYS[1]) == ARGV[1] then
			return redis.call("DEL", KEYS[1])
		else
			return 0
		end
	`
	result, err := l.client.Eval(ctx, script, []string{l.key}, l.value).Result()
	if err != nil {
		return false, fmt.Errorf("release lock: %w", err)
	}

	l.isHeld = false
	l.stopRenew = make(chan struct{})

	return result.(int64) == 1, nil
}

func (l *DistributedLock) startAutoRenew() {
	ticker := time.NewTicker(l.expiration / 3)
	defer ticker.Stop()

	for {
		select {
		case <-l.stopRenew:
			return
		case <-ticker.C:
			l.mu.Lock()
			if !l.isHeld {
				l.mu.Unlock()
				return
			}
			script := `
				if redis.call("GET", KEYS[1]) == ARGV[1] then
					return redis.call("EXPIRE", KEYS[1], ARGV[2])
				else
					return 0
				end
			`
			ttlSeconds := int(l.expiration.Seconds())
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			result, err := l.client.Eval(ctx, script, []string{l.key}, l.value, ttlSeconds).Result()
			cancel()
			if err != nil || result.(int64) == 0 {
				l.isHeld = false
				l.mu.Unlock()
				return
			}
			l.mu.Unlock()
		}
	}
}

func (l *DistributedLock) IsHeld() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.isHeld
}
