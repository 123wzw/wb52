package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/crawler/master/internal/config"
)

const (
	urlLockPrefix       = "crawler:lock:url:"
	taskQueueKey        = "crawler:queue:pending"
	runningTaskSet      = "crawler:set:running"
	nodeHeartbeatPrefix = "crawler:heartbeat:node:"
	statsPrefix         = "crawler:stats:"
)

type Cache struct {
	client *redis.Client
	cfg    *config.Config
}

func New(cfg *config.Config) (*Cache, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr(),
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("connect redis: %w", err)
	}

	return &Cache{
		client: client,
		cfg:    cfg,
	}, nil
}

func (c *Cache) Client() *redis.Client {
	return c.client
}

func (c *Cache) Close() error {
	return c.client.Close()
}

func (c *Cache) AcquireURLLock(ctx context.Context, url string, taskID string, ttl time.Duration) (bool, error) {
	key := urlLockPrefix + url
	ok, err := c.client.SetNX(ctx, key, taskID, ttl).Result()
	if err != nil {
		return false, fmt.Errorf("acquire url lock: %w", err)
	}
	return ok, nil
}

func (c *Cache) ReleaseURLLock(ctx context.Context, url string, taskID string) (bool, error) {
	key := urlLockPrefix + url
	script := `
		if redis.call("GET", KEYS[1]) == ARGV[1] then
			return redis.call("DEL", KEYS[1])
		else
			return 0
		end
	`
	result, err := c.client.Eval(ctx, script, []string{key}, taskID).Result()
	if err != nil {
		return false, fmt.Errorf("release url lock: %w", err)
	}
	return result.(int64) == 1, nil
}

func (c *Cache) ExtendURLLock(ctx context.Context, url string, taskID string, ttl time.Duration) (bool, error) {
	key := urlLockPrefix + url
	script := `
		if redis.call("GET", KEYS[1]) == ARGV[1] then
			return redis.call("EXPIRE", KEYS[1], ARGV[2])
		else
			return 0
		end
	`
	ttlSeconds := int(ttl.Seconds())
	result, err := c.client.Eval(ctx, script, []string{key}, taskID, ttlSeconds).Result()
	if err != nil {
		return false, fmt.Errorf("extend url lock: %w", err)
	}
	return result.(int64) == 1, nil
}

func (c *Cache) CheckURLLocked(ctx context.Context, url string) (bool, string, error) {
	key := urlLockPrefix + url
	result, err := c.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return false, "", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("check url lock: %w", err)
	}
	return true, result, nil
}

func (c *Cache) EnqueueTask(ctx context.Context, taskID string, priority int) error {
	score := float64(priority)*1e9 - float64(time.Now().UnixNano())
	err := c.client.ZAdd(ctx, taskQueueKey, &redis.Z{
		Score:  score,
		Member: taskID,
	}).Err()
	if err != nil {
		return fmt.Errorf("enqueue task: %w", err)
	}
	return nil
}

func (c *Cache) DequeueTasks(ctx context.Context, count int) ([]string, error) {
	results, err := c.client.ZPopMin(ctx, taskQueueKey, int64(count)).Result()
	if err != nil {
		return nil, fmt.Errorf("dequeue tasks: %w", err)
	}
	taskIDs := make([]string, 0, len(results))
	for _, z := range results {
		taskIDs = append(taskIDs, z.Member.(string))
	}
	return taskIDs, nil
}

func (c *Cache) AddRunningTask(ctx context.Context, taskID string) error {
	err := c.client.SAdd(ctx, runningTaskSet, taskID).Err()
	if err != nil {
		return fmt.Errorf("add running task: %w", err)
	}
	return nil
}

func (c *Cache) RemoveRunningTask(ctx context.Context, taskID string) error {
	err := c.client.SRem(ctx, runningTaskSet, taskID).Err()
	if err != nil {
		return fmt.Errorf("remove running task: %w", err)
	}
	return nil
}

func (c *Cache) GetRunningTasks(ctx context.Context) ([]string, error) {
	tasks, err := c.client.SMembers(ctx, runningTaskSet).Result()
	if err != nil {
		return nil, fmt.Errorf("get running tasks: %w", err)
	}
	return tasks, nil
}

func (c *Cache) UpdateNodeHeartbeat(ctx context.Context, nodeID string, data []byte) error {
	key := nodeHeartbeatPrefix + nodeID
	ttl := time.Duration(c.cfg.Scheduler.HeartbeatTimeout*2) * time.Second
	err := c.client.Set(ctx, key, data, ttl).Err()
	if err != nil {
		return fmt.Errorf("update node heartbeat: %w", err)
	}
	return nil
}

func (c *Cache) GetNodeHeartbeat(ctx context.Context, nodeID string) ([]byte, error) {
	key := nodeHeartbeatPrefix + nodeID
	data, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, fmt.Errorf("get node heartbeat: %w", err)
	}
	return data, nil
}

func (c *Cache) GetQueueLength(ctx context.Context) (int64, error) {
	return c.client.ZCard(ctx, taskQueueKey).Result()
}

func (c *Cache) IncrementStats(ctx context.Context, key string, value int64) error {
	return c.client.IncrBy(ctx, statsPrefix+key, value).Err()
}

func (c *Cache) GetStats(ctx context.Context, key string) (int64, error) {
	val, err := c.client.Get(ctx, statsPrefix+key).Int64()
	if err == redis.Nil {
		return 0, nil
	}
	return val, err
}

func (c *Cache) ClearAllURLLocks(ctx context.Context) error {
	pattern := urlLockPrefix + "*"
	iter := c.client.Scan(ctx, 0, pattern, 0).Iterator()
	for iter.Next(ctx) {
		if err := c.client.Del(ctx, iter.Val()).Err(); err != nil {
			return fmt.Errorf("clear url lock: %w", err)
		}
	}
	if err := iter.Err(); err != nil {
		return fmt.Errorf("scan url locks: %w", err)
	}
	return nil
}

func (c *Cache) IsTaskInQueue(ctx context.Context, taskID string) (bool, error) {
	_, err := c.client.ZScore(ctx, taskQueueKey, taskID).Result()
	if err == redis.Nil {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check task in queue: %w", err)
	}
	return true, nil
}
