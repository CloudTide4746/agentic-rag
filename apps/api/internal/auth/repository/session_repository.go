package repository

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"teamflow/internal/auth"
	"teamflow/internal/auth/service"
	"teamflow/internal/infrastructure/faults"
)

func (r *UserRepository) ByID(ctx context.Context, id uint) (*auth.User, error) {
	var record userRecord
	if err := r.db.WithContext(ctx).Where("id = ? AND status = ?", id, 1).First(&record).Error; err != nil {
		return nil, userReadError(err)
	}
	return toUser(&record), nil
}

func sessionKey(id uint) string { return fmt.Sprintf("auth:v2:user:%d", id) }

var createSession = redis.NewScript(`
redis.call('DEL', KEYS[1])
redis.call('HSET', KEYS[1], 'sid', ARGV[1], 'hash', ARGV[2], 'expires', ARGV[3])
redis.call('EXPIREAT', KEYS[1], ARGV[3])
return 1`)

func (s *RedisSessions) Create(ctx context.Context, value service.Session) error {
	return createSession.Run(ctx, s.client, []string{sessionKey(value.UserID)}, value.ID, value.RefreshHash, value.ExpiresAt.Unix()).Err()
}

func (s *RedisSessions) Find(ctx context.Context, id uint) (*service.Session, error) {
	value, err := s.client.HGetAll(ctx, sessionKey(id)).Result()
	if err != nil {
		return nil, err
	}
	if len(value) == 0 {
		return nil, nil
	}
	expires, err := strconv.ParseInt(value["expires"], 10, 64)
	if err != nil || value["sid"] == "" || value["hash"] == "" {
		return nil, fmt.Errorf("invalid stored authentication session")
	}
	return &service.Session{UserID: id, ID: value["sid"], RefreshHash: value["hash"], ExpiresAt: time.Unix(expires, 0).UTC()}, nil
}

var rotateSession = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'sid') ~= ARGV[1] then return 0 end
if redis.call('HGET', KEYS[1], 'hash') == ARGV[2] then
 redis.call('HSET', KEYS[1], 'previous', ARGV[2], 'hash', ARGV[3], 'rotated', ARGV[4])
 return 1
end
if redis.call('HGET', KEYS[1], 'previous') == ARGV[2] then
 local rotated = tonumber(redis.call('HGET', KEYS[1], 'rotated') or '0')
 if tonumber(ARGV[4]) - rotated <= 5000 then return 2 end
 redis.call('DEL', KEYS[1])
end
return 0`)

func (s *RedisSessions) Rotate(ctx context.Context, id uint, sid, oldHash, nextHash string, now time.Time) error {
	result, err := rotateSession.Run(ctx, s.client, []string{sessionKey(id)}, sid, oldHash, nextHash, now.UnixMilli()).Int()
	if err != nil {
		return err
	}
	switch result {
	case 1:
		return nil
	case 2:
		return faults.ErrRefreshConflict
	default:
		return faults.ErrUnauthenticated
	}
}

var revokeSession = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'sid') == ARGV[1] and
 (redis.call('HGET', KEYS[1], 'hash') == ARGV[2] or redis.call('HGET', KEYS[1], 'previous') == ARGV[2]) then
 return redis.call('DEL', KEYS[1])
end
return 0`)

func (s *RedisSessions) Revoke(ctx context.Context, id uint, sid, hash string) error {
	return revokeSession.Run(ctx, s.client, []string{sessionKey(id)}, sid, hash).Err()
}

var _ service.LifecycleSessions = (*RedisSessions)(nil)
