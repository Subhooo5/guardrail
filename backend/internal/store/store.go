// Package store owns the Postgres and Redis clients shared by the rest of the
// backend. It deals only with connectivity and lifecycle; query logic lives in
// the packages that need it.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Store holds the process-wide database handles.
type Store struct {
	DB    *pgxpool.Pool
	Redis *redis.Client
}

// Open dials Postgres and Redis and verifies both are reachable. It returns an
// error if either connection cannot be established.
func Open(ctx context.Context, databaseURL, redisURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse config: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping: %w", err)
	}

	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("redis: parse url: %w", err)
	}
	rdb := redis.NewClient(opts)
	if err := rdb.Ping(ctx).Err(); err != nil {
		pool.Close()
		rdb.Close()
		return nil, fmt.Errorf("redis: ping: %w", err)
	}

	return &Store{DB: pool, Redis: rdb}, nil
}

// Close releases both connections.
func (s *Store) Close() {
	if s.DB != nil {
		s.DB.Close()
	}
	if s.Redis != nil {
		s.Redis.Close()
	}
}
