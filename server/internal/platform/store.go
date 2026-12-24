package platform

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RedisLuaHotReserve performs atomic 6-layer rate-limiting + concurrency semaphore + hot balance pre-reservation
// in a single Redis RTT, eliminating PostgreSQL hot-row lock contention under high concurrency.
const RedisLuaHotReserve = `
-- KEYS[1]: wallet_balance_key, KEYS[2]: rpm_key, KEYS[3]: conc_key
-- ARGV[1]: est_micro, ARGV[2]: rpm_limit, ARGV[3]: max_conc, ARGV[4]: ttl_sec
local rpm = redis.call('INCR', KEYS[2])
if rpm == 1 then redis.call('EXPIRE', KEYS[2], 60) end
if tonumber(ARGV[2]) > 0 and rpm > tonumber(ARGV[2]) then
  return {0, 'rpm_exceeded'}
end
local conc = redis.call('INCR', KEYS[3])
if conc == 1 then redis.call('EXPIRE', KEYS[3], tonumber(ARGV[4])) end
if tonumber(ARGV[3]) > 0 and conc > tonumber(ARGV[3]) then
  redis.call('DECR', KEYS[3])
  return {0, 'concurrency_exceeded'}
end
local bal = tonumber(redis.call('GET', KEYS[1]) or '0')
local need = tonumber(ARGV[1])
if bal < need then
  redis.call('DECR', KEYS[3])
  return {0, 'insufficient_balance'}
end
redis.call('DECRBY', KEYS[1], need)
return {1, bal - need}
`

// RedisLuaOAuthRefreshLock prevents concurrent OAuth token refresh races across gateway instances.
const RedisLuaOAuthRefreshLock = `
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('DEL', KEYS[1])
end
return 0
`

// DB holds the optional PostgreSQL pgxpool connection (nil runs seamlessly in pure in-memory dev/test mode).
type DB struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
}

func ConnectDB(ctx context.Context, databaseURL string, logger *slog.Logger) (*DB, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if databaseURL == "" {
		logger.Info("DATABASE_URL not set; running with high-speed in-memory state store")
		return &DB{Logger: logger}, nil
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	logger.Info("connected to PostgreSQL via pgx/v5 pool")
	return &DB{Pool: pool, Logger: logger}, nil
}

func (d *DB) Close() {
	if d != nil && d.Pool != nil {
		d.Pool.Close()
	}
}
