package realtime

import (
	"sync"
	"time"

	"teamflow/internal/notification"

	"github.com/gorilla/websocket"
)

type client struct {
	id      uint64
	user    uint
	conn    *websocket.Conn
	queue   chan uint
	done    chan struct{}
	once    sync.Once
	mu      sync.Mutex
	pending map[uint]bool
}

func (c *client) stop(code int, reason string) {
	c.once.Do(func() {
		close(c.done)
		_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
		_ = c.conn.Close()
	})
}
func (c *client) enqueue(id uint) {
	c.mu.Lock()
	if c.pending[id] {
		c.mu.Unlock()
		return
	}
	select {
	case <-c.done:
		c.mu.Unlock()
		return
	case c.queue <- id:
		c.pending[id] = true
		c.mu.Unlock()
	default:
		c.mu.Unlock()
		c.stop(4429, "slow connection")
	}
}
func (c *client) received(id uint) { c.mu.Lock(); delete(c.pending, id); c.mu.Unlock() }

type Hub struct {
	mu      sync.Mutex
	users   map[uint]map[uint64]*client
	next    uint64
	count   int
	closing bool
	wg      sync.WaitGroup
}

func NewHub() *Hub { return &Hub{users: make(map[uint]map[uint64]*client)} }
func (h *Hub) register(conn *websocket.Conn, user uint) *client {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing || h.count >= 1000 || len(h.users[user]) >= 5 {
		return nil
	}
	h.next++
	c := &client{id: h.next, user: user, conn: conn, queue: make(chan uint, 32), done: make(chan struct{}), pending: make(map[uint]bool)}
	if h.users[user] == nil {
		h.users[user] = make(map[uint64]*client)
	}
	h.users[user][c.id] = c
	h.count++
	h.wg.Add(1)
	return c
}
func (h *Hub) unregister(c *client) {
	h.mu.Lock()
	if h.users[c.user][c.id] == c {
		delete(h.users[c.user], c.id)
		h.count--
		if len(h.users[c.user]) == 0 {
			delete(h.users, c.user)
		}
		h.wg.Done()
	}
	h.mu.Unlock()
	c.stop(websocket.CloseNormalClosure, "connection closed")
}
func (h *Hub) snapshot(user uint) []*client {
	h.mu.Lock()
	defer h.mu.Unlock()
	var clients []*client
	for id, connections := range h.users {
		if user != 0 && id != user {
			continue
		}
		for _, c := range connections {
			clients = append(clients, c)
		}
	}
	return clients
}
func (h *Hub) Notify(signal notification.Wakeup) {
	for _, c := range h.snapshot(signal.UserID) {
		c.enqueue(signal.NotificationID)
	}
}
func (h *Hub) Resync() {
	for _, c := range h.snapshot(0) {
		c.enqueue(0)
	}
}
func (h *Hub) Close() {
	h.mu.Lock()
	h.closing = true
	h.mu.Unlock()
	var closing sync.WaitGroup
	for _, c := range h.snapshot(0) {
		closing.Add(1)
		go func() { defer closing.Done(); c.stop(websocket.CloseGoingAway, "server shutdown") }()
	}
	closing.Wait()
	// Each network writer/read is already bounded. The composition root bounds
	// waiting for all connection and subscriber owners to finish.
}
func (h *Hub) Wait() { h.wg.Wait() }
