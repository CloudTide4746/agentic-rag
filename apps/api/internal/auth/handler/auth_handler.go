package handler

import (
	"context"
	"time"

	"teamflow/internal/auth"
)

type RegisterReq struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}
type LoginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
type AuthResp struct {
	Token     string    `json:"token"`
	User      auth.User `json:"user"`
	ExpiresAt time.Time `json:"expires_at"`
}

// SessionResult keeps the refresh credential out of JSON and public logs.
type SessionResult struct {
	Response          AuthResp
	RefreshCredential string    `json:"-"`
	RefreshExpiresAt  time.Time `json:"-"`
}

type SessionHandler interface {
	LoginSession(context.Context, *LoginReq) (*SessionResult, error)
	Refresh(context.Context, string) (*SessionResult, error)
	Logout(context.Context, string) error
	CurrentUser(context.Context, string) (*auth.User, error)
}

type AuthHandler interface {
	Register(ctx context.Context, req *RegisterReq) (*auth.User, error)
	Login(ctx context.Context, req *LoginReq) (*AuthResp, error)
	Authenticate(ctx context.Context, token string) (*auth.Identity, error)
}
