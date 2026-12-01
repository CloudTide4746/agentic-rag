package realtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"teamflow/internal/auth"
	"teamflow/internal/infrastructure/faults"
	"teamflow/internal/infrastructure/httpx"
	"teamflow/internal/notification"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

type Authenticator interface {
	Authenticate(context.Context, string) (*auth.Identity, error)
}
type Inbox interface {
	Get(context.Context, uint, uint) (*notification.Item, error)
}
type Gateway struct {
	hub      *Hub
	auth     Authenticator
	inbox    Inbox
	upgrader websocket.Upgrader
	mu       sync.Mutex
	pending  map[string]int
	total    int
}

func NewGateway(hub *Hub, auth Authenticator, inbox Inbox, origins []string) *Gateway {
	allowed := map[string]bool{}
	for _, origin := range origins {
		if origin = strings.TrimSpace(origin); origin != "" {
			allowed[origin] = true
		}
	}
	g := &Gateway{hub: hub, auth: auth, inbox: inbox, pending: map[string]int{}}
	g.upgrader = websocket.Upgrader{HandshakeTimeout: 5 * time.Second, ReadBufferSize: 4096, WriteBufferSize: 4096, CheckOrigin: func(r *http.Request) bool {
		return len(r.Header.Values("Origin")) == 1 && allowed[r.Header.Get("Origin")]
	}}
	return g
}
func (g *Gateway) reserve(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.total >= 100 || g.pending[ip] >= 5 {
		return false
	}
	g.total++
	g.pending[ip]++
	return true
}
func (g *Gateway) release(ip string) {
	g.mu.Lock()
	g.total--
	g.pending[ip]--
	if g.pending[ip] == 0 {
		delete(g.pending, ip)
	}
	g.mu.Unlock()
}

func (g *Gateway) Handle(c *gin.Context) {
	if c.Request.URL.RawQuery != "" {
		httpx.Fail(c, 400, "INVALID_ARGUMENT", "WebSocket 不接受查询凭据")
		return
	}
	// Only the actual peer is trusted. Forwarded headers cannot bypass quotas.
	ip, _, err := net.SplitHostPort(c.Request.RemoteAddr)
	if err != nil {
		httpx.Fail(c, 400, "INVALID_ARGUMENT", "连接地址无效")
		return
	}
	if !g.reserve(ip) {
		httpx.Fail(c, 429, "CONNECTION_LIMIT", "连接数已达上限")
		return
	}
	held := true
	defer func() {
		if held {
			g.release(ip)
		}
	}()
	conn, err := g.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.SetReadLimit(4096)
	deadline := time.Now().Add(5 * time.Second)
	if conn.SetReadDeadline(deadline) != nil {
		return
	}
	kind, body, err := conn.ReadMessage()
	if err != nil {
		return
	}
	var frame struct {
		V     int    `json:"v"`
		Type  string `json:"type"`
		Token string `json:"access_token"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	decodeErr := decoder.Decode(&frame)
	var extra any
	if kind != websocket.TextMessage || decodeErr != nil || decoder.Decode(&extra) != io.EOF || frame.V != 1 || frame.Type != "auth" || frame.Token == "" {
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4401, "invalid authentication frame"), time.Now().Add(time.Second))
		return
	}
	authCtx, cancel := context.WithDeadline(c.Request.Context(), deadline)
	authCtx, timeout := context.WithTimeout(authCtx, 2*time.Second)
	identity, err := g.auth.Authenticate(authCtx, frame.Token)
	timeout()
	cancel()
	if err != nil || identity == nil || identity.ExpiresAt.IsZero() || !time.Now().Before(identity.ExpiresAt) {
		code := 4401
		if errors.Is(err, faults.ErrAuthUnavailable) {
			code = 4503
		}
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, "authentication failed"), time.Now().Add(time.Second))
		return
	}
	g.release(ip)
	held = false
	client := g.hub.register(conn, identity.UserID)
	if client == nil {
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4429, "connection limit"), time.Now().Add(time.Second))
		return
	}
	defer g.hub.unregister(client)
	ctx, stop := context.WithCancel(c.Request.Context())
	defer stop()
	// JWT expiry has its own deadline; it does not wait for the session ticker.
	expires := time.AfterFunc(time.Until(identity.ExpiresAt), func() { client.stop(4401, "access token expired") })
	defer expires.Stop()
	readerDone := make(chan struct{})
	go func() { defer close(readerDone); g.read(client) }()
	checkerDone := make(chan struct{})
	go func() {
		defer close(checkerDone)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-client.done:
				return
			case <-ticker.C:
				if !g.check(ctx, client, frame.Token) {
					return
				}
			}
		}
	}()
	g.write(ctx, client, frame.Token)
	client.stop(websocket.CloseNormalClosure, "writer ended")
	stop()
	<-readerDone
	<-checkerDone
}

func (g *Gateway) read(c *client) {
	if c.conn.SetReadDeadline(time.Now().Add(60*time.Second)) != nil {
		c.stop(4503, "read deadline failed")
		return
	}
	c.conn.SetPongHandler(func(string) error { return c.conn.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			c.stop(websocket.CloseNormalClosure, "read ended")
			return
		}
		c.stop(4403, "unsupported frame")
		return
	}
}

func (g *Gateway) check(ctx context.Context, c *client, token string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	identity, err := g.auth.Authenticate(ctx, token)
	if err != nil || identity == nil || identity.UserID != c.user {
		code := 4401
		if err != nil && !errors.Is(err, faults.ErrUnauthenticated) {
			code = 4503
		}
		c.stop(code, "authentication unavailable or revoked")
		return false
	}
	return true
}
func writeFrame(c *client, kind string, data any) error {
	frame := struct {
		V    int    `json:"v"`
		Type string `json:"type"`
		Data any    `json:"data,omitempty"`
	}{1, kind, data}
	body, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	if len(body) > 16<<10 {
		body = []byte(`{"v":1,"type":"resync_required"}`)
	}
	if err := c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	return c.conn.WriteMessage(websocket.TextMessage, body)
}
func (g *Gateway) write(ctx context.Context, c *client, token string) {
	if err := writeFrame(c, "ready", nil); err != nil {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.done:
			return
		case <-ping.C:
			if err := c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
				return
			}
		case id := <-c.queue:
			c.received(id)
			if id == 0 {
				if writeFrame(c, "resync_required", nil) != nil {
					return
				}
				continue
			}
			if !g.check(ctx, c, token) {
				return
			}
			readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			item, err := g.inbox.Get(readCtx, c.user, id)
			cancel()
			if errors.Is(err, faults.ErrNotFound) || errors.Is(err, faults.ErrForbidden) {
				continue
			}
			if err != nil {
				c.stop(4503, "notification unavailable")
				return
			}
			if err := writeFrame(c, "notification", item); err != nil {
				return
			}
		}
	}
}
