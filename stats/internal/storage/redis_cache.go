package storage

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct {
	rdb *redis.Client
}

func NewCache(addr string) *Cache {
	return &Cache{rdb: redis.NewClient(&redis.Options{Addr: addr})}
}

func (c *Cache) Ping(ctx context.Context) error {
	return c.rdb.Ping(ctx).Err()
}

func overviewCacheKey(userID string) string { return "stats:overview:" + userID }
func recordsCacheKey(userID string) string  { return "stats:records:" + userID }

func encodeCacheValue(value interface{}) ([]byte, error)     { return json.Marshal(value) }
func decodeCacheValue(data []byte, target interface{}) error { return json.Unmarshal(data, target) }

func (c *Cache) GetOverview(ctx context.Context, userID string) (*Overview, error) {
	b, err := c.rdb.Get(ctx, overviewCacheKey(userID)).Bytes()
	if err != nil {
		return nil, err
	}
	var o Overview
	if err := decodeCacheValue(b, &o); err != nil {
		return nil, err
	}
	return &o, nil
}

func (c *Cache) SetOverview(ctx context.Context, userID string, o *Overview) error {
	b, err := encodeCacheValue(o)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, overviewCacheKey(userID), b, 5*time.Minute).Err()
}

func (c *Cache) GetRecords(ctx context.Context, userID string) ([]Record, error) {
	b, err := c.rdb.Get(ctx, recordsCacheKey(userID)).Bytes()
	if err != nil {
		return nil, err
	}
	var r []Record
	if err := decodeCacheValue(b, &r); err != nil {
		return nil, err
	}
	return r, nil
}

func (c *Cache) SetRecords(ctx context.Context, userID string, r []Record) error {
	b, err := encodeCacheValue(r)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, recordsCacheKey(userID), b, 5*time.Minute).Err()
}

func (c *Cache) Invalidate(ctx context.Context, userID string) {
	_ = c.rdb.Del(ctx, overviewCacheKey(userID), recordsCacheKey(userID)).Err()
}

func (c *Cache) Close() error {
	return c.rdb.Close()
}
