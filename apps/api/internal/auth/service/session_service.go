package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"teamflow/internal/auth"
	"teamflow/internal/auth/handler"
	"teamflow/internal/infrastructure/faults"
)

const AccessTTL = 15 * time.Minute
const RefreshTTL = 7 * 24 * time.Hour

type Session struct {
	UserID      uint
	ID          string
	RefreshHash string
	ExpiresAt   time.Time
}

// LifecycleSessions is the authentication-owned atomic session boundary.
type LifecycleSessions interface {
	Create(context.Context, Session) error
	Find(context.Context, uint) (*Session, error)
	Rotate(context.Context, uint, string, string, string, time.Time) error
	Revoke(context.Context, uint, string, string) error
}

type SessionUsers interface {
	UserRepository
	ByID(context.Context, uint) (*auth.User, error)
}

type SessionSigner interface {
	TokenSigner
	SignSession(uint, string, string, time.Time) (string, error)
}

// SessionService adds recovery without changing the legacy constructor contract.
type SessionService struct {
	*AuthService
	users  SessionUsers
	store  LifecycleSessions
	signer SessionSigner
}

func NewSessionService(users SessionUsers, sessions LifecycleSessions, signer SessionSigner) *SessionService {
	return &SessionService{AuthService: NewAuthService(users, nil, signer), users: users, store: sessions, signer: signer}
}

func (s *SessionService) Login(ctx context.Context, req *handler.LoginReq) (*handler.AuthResp, error) {
	result, err := s.LoginSession(ctx, req)
	if err != nil {
		return nil, err
	}
	return &result.Response, nil
}

func (s *SessionService) LoginSession(ctx context.Context, req *handler.LoginReq) (*handler.SessionResult, error) {
	user, err := s.verifyLogin(ctx, req)
	if err != nil {
		if !errors.Is(err, faults.ErrValidation) && !errors.Is(err, faults.ErrUnauthenticated) {
			return nil, unavailable(err)
		}
		return nil, err
	}
	id, err := strconv.ParseUint(user.ID, 10, 64)
	if err != nil || id == 0 {
		return nil, faults.ErrUnauthenticated
	}
	sid, err := randomSecret()
	if err != nil {
		return nil, err
	}
	secret, err := randomSecret()
	if err != nil {
		return nil, err
	}
	session := Session{UserID: uint(id), ID: sid, RefreshHash: digest(secret), ExpiresAt: time.Now().UTC().Add(RefreshTTL)}
	result, err := s.issue(user, session, secret)
	if err != nil {
		return nil, err
	}
	if err := s.store.Create(ctx, session); err != nil {
		return nil, unavailable(err)
	}
	return result, nil
}

func (s *SessionService) Refresh(ctx context.Context, credential string) (*handler.SessionResult, error) {
	id, sid, secret, err := parseCredential(credential)
	if err != nil {
		return nil, err
	}
	session, err := s.store.Find(ctx, id)
	if err != nil {
		return nil, unavailable(err)
	}
	if session == nil || session.ID != sid || !time.Now().Before(session.ExpiresAt) {
		return nil, faults.ErrUnauthenticated
	}
	user, err := s.users.ByID(ctx, id)
	if errors.Is(err, faults.ErrNotFound) {
		return nil, faults.ErrUnauthenticated
	}
	if err != nil {
		return nil, unavailable(err)
	}
	next, err := randomSecret()
	if err != nil {
		return nil, err
	}
	result, err := s.issue(user, *session, next)
	if err != nil {
		return nil, err
	}
	err = s.store.Rotate(ctx, id, sid, digest(secret), digest(next), time.Now().UTC())
	if errors.Is(err, faults.ErrUnauthenticated) || errors.Is(err, faults.ErrRefreshConflict) {
		return nil, err
	}
	if err != nil {
		return nil, unavailable(err)
	}
	return result, nil
}

func (s *SessionService) Logout(ctx context.Context, credential string) error {
	id, sid, secret, err := parseCredential(credential)
	if err != nil {
		return nil
	} // Missing/invalid cookie is already logged out.
	if err := s.store.Revoke(ctx, id, sid, digest(secret)); err != nil {
		return unavailable(err)
	}
	return nil
}

func (s *SessionService) Authenticate(ctx context.Context, token string) (*auth.Identity, error) {
	claims, err := s.signer.Parse(token)
	if err != nil || claims.SessionID == "" {
		return nil, faults.ErrUnauthenticated
	}
	session, err := s.store.Find(ctx, claims.UserID)
	if err != nil {
		return nil, unavailable(err)
	}
	if session == nil || session.ID != claims.SessionID || !time.Now().Before(session.ExpiresAt) {
		return nil, faults.ErrUnauthenticated
	}
	return &auth.Identity{UserID: claims.UserID, Username: claims.Username, ExpiresAt: claims.ExpiresAt}, nil
}

func (s *SessionService) CurrentUser(ctx context.Context, token string) (*auth.User, error) {
	identity, err := s.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	user, err := s.users.ByID(ctx, identity.UserID)
	if errors.Is(err, faults.ErrNotFound) {
		return nil, faults.ErrUnauthenticated
	}
	if err != nil {
		return nil, unavailable(err)
	}
	return user, nil
}

func (s *SessionService) issue(user *auth.User, session Session, secret string) (*handler.SessionResult, error) {
	expires := time.Now().UTC().Add(AccessTTL)
	if session.ExpiresAt.Before(expires) {
		expires = session.ExpiresAt
	}
	token, err := s.signer.SignSession(session.UserID, user.Username, session.ID, expires)
	if err != nil {
		return nil, err
	}
	return &handler.SessionResult{Response: handler.AuthResp{Token: token, User: *user, ExpiresAt: expires}, RefreshCredential: fmt.Sprintf("%d.%s.%s", session.UserID, session.ID, secret), RefreshExpiresAt: session.ExpiresAt}, nil
}

func randomSecret() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", fmt.Errorf("generate session credential: %w", err)
	}
	return hex.EncodeToString(value[:]), nil
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func parseCredential(raw string) (uint, string, string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || len(parts[1]) != 64 || len(parts[2]) != 64 {
		return 0, "", "", faults.ErrUnauthenticated
	}
	id, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil || id == 0 || uint64(uint(id)) != id {
		return 0, "", "", faults.ErrUnauthenticated
	}
	if _, err := hex.DecodeString(parts[1] + parts[2]); err != nil {
		return 0, "", "", faults.ErrUnauthenticated
	}
	return uint(id), parts[1], parts[2], nil
}

func unavailable(err error) error {
	return fmt.Errorf("authentication storage: %w: %w", faults.ErrAuthUnavailable, err)
}

var _ handler.AuthHandler = (*SessionService)(nil)
var _ handler.SessionHandler = (*SessionService)(nil)
