// Package messaging owns AMQP topology and delivery lifecycle, not business rules.
package messaging

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const Exchange = "agentic-rag.notifications.v1"
const Queue = Exchange + ".assigned"
const routingKey = "task.assigned.v1"
const parking = Exchange + ".parking"

var retryDelays = []int{5000, 30000, 300000}

// The library owns AMQP framing/heartbeat. Bound socket writes because
// PublishWithContext does not interrupt an already blocking network write.
type boundedConn struct{ net.Conn }

func (c boundedConn) Write(p []byte) (int, error) {
	if err := c.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return 0, err
	}
	return c.Conn.Write(p)
}

func connect(ctx context.Context, url string) (*amqp.Connection, error) {
	var stopHandshake func() bool
	defer func() {
		if stopHandshake != nil {
			stopHandshake()
		}
	}()
	conn, err := amqp.DialConfig(url, amqp.Config{Heartbeat: 10 * time.Second, Locale: "en_US", Dial: func(network, address string) (net.Conn, error) {
		c, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			_ = c.Close()
			return nil, err
		}
		stopHandshake = context.AfterFunc(ctx, func() { _ = c.Close() })
		return boundedConn{c}, nil
	}})
	// AMQP errors can contain the broker URL; return a safe classification.
	if err != nil {
		return nil, errors.New("RabbitMQ connection unavailable")
	}
	return conn, nil
}

func declare(ch *amqp.Channel) error {
	if err := ch.ExchangeDeclare(Exchange, "direct", true, false, false, false, nil); err != nil {
		return err
	}
	if err := ch.ExchangeDeclare(Exchange+".retry", "direct", true, false, false, false, nil); err != nil {
		return err
	}
	if err := ch.ExchangeDeclare(parking, "direct", true, false, false, false, nil); err != nil {
		return err
	}
	for _, name := range []string{Queue, parking} {
		args := amqp.Table{"x-queue-type": "quorum", "x-overflow": "reject-publish", "x-delivery-limit": int32(-1)}
		if _, err := ch.QueueDeclare(name, true, false, false, false, args); err != nil {
			return err
		}
		ex, key := Exchange, routingKey
		if name == parking {
			ex, key = parking, "park"
		}
		if err := ch.QueueBind(name, key, ex, false, nil); err != nil {
			return err
		}
	}
	for i, delay := range retryDelays {
		name := Exchange + ".retry." + strconv.Itoa(i+1)
		args := amqp.Table{"x-queue-type": "quorum", "x-message-ttl": int32(delay), "x-dead-letter-exchange": Exchange, "x-dead-letter-routing-key": routingKey, "x-dead-letter-strategy": "at-least-once", "x-overflow": "reject-publish", "x-delivery-limit": int32(-1)}
		if _, err := ch.QueueDeclare(name, true, false, false, false, args); err != nil {
			return err
		}
		if err := ch.QueueBind(name, strconv.Itoa(i+1), Exchange+".retry", false, nil); err != nil {
			return err
		}
	}
	return nil
}

// Publisher has one owner goroutine and at most one outstanding message. A new
// connection/channel resets the delivery-tag generation after unknown outcomes.
type Publisher struct {
	url      string
	conn     *amqp.Connection
	ch       *amqp.Channel
	confirms <-chan amqp.Confirmation
	returns  <-chan amqp.Return
	closed   <-chan *amqp.Error
}

func NewPublisher(url string) *Publisher { return &Publisher{url: url} }
func (p *Publisher) Close() {
	if p.conn != nil {
		_ = p.conn.CloseDeadline(time.Now().Add(time.Second))
	}
	p.conn, p.ch = nil, nil
}
func (p *Publisher) open(ctx context.Context) error {
	conn, err := connect(ctx, p.url)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.CloseDeadline(time.Now()) })
	defer stop()
	ch, err := conn.Channel()
	if err == nil {
		err = declare(ch)
	}
	if err == nil {
		err = ch.Confirm(false)
	}
	if err != nil {
		_ = conn.CloseDeadline(time.Now().Add(time.Second))
		return errors.New("RabbitMQ publisher topology unavailable")
	}
	p.conn, p.ch = conn, ch
	p.confirms = ch.NotifyPublish(make(chan amqp.Confirmation, 1))
	p.returns = ch.NotifyReturn(make(chan amqp.Return, 1))
	p.closed = ch.NotifyClose(make(chan *amqp.Error, 1))
	return nil
}

func (p *Publisher) Publish(ctx context.Context, exchange, key, id string, body []byte, attempt int) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if p.ch == nil {
		if err := p.open(ctx); err != nil {
			return err
		}
	}
	conn := p.conn
	stop := context.AfterFunc(ctx, func() { _ = conn.CloseDeadline(time.Now()) })
	defer stop()
	// Close the ambiguous generation on every failure. Do not reuse it even
	// when a late confirmation may subsequently arrive.
	defer func() {
		if err != nil {
			p.Close()
		}
	}()
	tag := p.ch.GetNextPublishSeqNo()
	err = p.ch.PublishWithContext(ctx, exchange, key, true, false, amqp.Publishing{MessageId: id, Type: routingKey, ContentType: "application/json", DeliveryMode: amqp.Persistent, Timestamp: time.Now().UTC(), Headers: amqp.Table{"attempt": int32(attempt)}, Body: body})
	if err != nil {
		return errors.New("RabbitMQ publish outcome unknown")
	}
	returned := false
	for {
		select {
		case r, ok := <-p.returns:
			if !ok || r.MessageId != id {
				return errors.New("RabbitMQ return generation mismatch")
			}
			returned = true
		case confirmation, ok := <-p.confirms:
			if !ok || confirmation.DeliveryTag != tag {
				return errors.New("RabbitMQ confirmation generation mismatch")
			}
			// RabbitMQ sends Return before Confirm for unroutable mandatory
			// messages; amqp091-go dispatches Return synchronously first.
			select {
			case r, ok := <-p.returns:
				if !ok || r.MessageId != id {
					return errors.New("RabbitMQ return generation mismatch")
				}
				returned = true
			default:
			}
			if !confirmation.Ack || returned {
				return errors.New("RabbitMQ publish rejected or unroutable")
			}
			return nil
		case <-p.closed:
			return errors.New("RabbitMQ channel closed with unknown publish outcome")
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (p *Publisher) PublishEvent(ctx context.Context, id string, body []byte) error {
	return p.Publish(ctx, Exchange, routingKey, id, body, 0)
}

func consume(ctx context.Context, url string, health func(int), handle func(context.Context, amqp.Delivery) error) error {
	conn, err := connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.CloseDeadline(time.Now().Add(time.Second))
	stop := context.AfterFunc(ctx, func() { _ = conn.CloseDeadline(time.Now().Add(time.Second)) })
	defer stop()
	setupDeadline := time.AfterFunc(5*time.Second, func() { _ = conn.CloseDeadline(time.Now()) })
	defer setupDeadline.Stop()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := declare(ch); err != nil {
		return errors.New("RabbitMQ consumer topology unavailable")
	}
	parked, err := ch.QueueInspect(parking)
	if err != nil {
		return err
	}
	health(parked.Messages)
	if err := ch.Qos(1, 0, false); err != nil {
		return err
	}
	deliveries, err := ch.Consume(Queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	if !setupDeadline.Stop() {
		return errors.New("RabbitMQ consumer setup timed out")
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("RabbitMQ delivery stream closed")
			}
			if err := handle(ctx, d); err != nil {
				return err
			}
		}
	}
}

func retryTarget(attempt int, permanent bool) (string, string, int) {
	if permanent || attempt >= len(retryDelays) {
		return parking, "park", attempt
	}
	return Exchange + ".retry", fmt.Sprint(attempt + 1), attempt + 1
}
