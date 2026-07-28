package messaging

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RabbitConn is a connection to RabbitMQ with automatic reconnect.
type RabbitConn struct {
	uri    string
	mu     sync.RWMutex
	conn   *amqp.Connection
	ch     *amqp.Channel
	closed bool
	stopCh chan struct{}
}

// NewRabbitConn dials and returns a connection that publishes with confirms.
func NewRabbitConn(ctx context.Context, uri string) (*RabbitConn, error) {
	rc := &RabbitConn{uri: uri, stopCh: make(chan struct{})}
	if err := rc.connect(ctx); err != nil {
		return nil, err
	}
	go rc.reconnectLoop()
	return rc, nil
}

func (rc *RabbitConn) connect(ctx context.Context) error {
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_ = dialCtx // amqp.Dial does not accept context; we use a deadline.

	conn, err := amqp.DialConfig(rc.uri, amqp.Config{
		Heartbeat: 10 * time.Second,
		Locale:    "en_US",
	})
	if err != nil {
		return fmt.Errorf("dial rabbitmq: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("open channel: %w", err)
	}
	// Enable publisher confirms.
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("enable confirms: %w", err)
	}
	rc.mu.Lock()
	rc.conn = conn
	rc.ch = ch
	rc.mu.Unlock()
	return nil
}

func (rc *RabbitConn) reconnectLoop() {
	for {
		rc.mu.RLock()
		conn := rc.conn
		closed := rc.closed
		rc.mu.RUnlock()
		if closed {
			return
		}
		notify := conn.NotifyClose(make(chan *amqp.Error, 1))
		select {
		case err := <-notify:
			if err != nil {
				fmt.Printf("[rabbitmq] connection closed: %v; reconnecting in 3s\n", err)
			}
			time.Sleep(3 * time.Second)
			_ = rc.connect(context.Background())
		case <-rc.stopCh:
			return
		}
	}
}

// Publish sends a persistent message and waits for broker confirm.
func (rc *RabbitConn) Publish(ctx context.Context, exchange, routingKey string, body []byte, headers map[string]any) error {
	rc.mu.RLock()
	ch := rc.ch
	rc.mu.RUnlock()
	if ch == nil {
		return errors.New("rabbitmq channel not ready")
	}

	publishCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))

	hdrs := amqp.Table{}
	for k, v := range headers {
		hdrs[k] = v
	}

	err := ch.PublishWithContext(publishCtx,
		exchange, routingKey,
		false, false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Headers:      hdrs,
			Timestamp:    time.Now().UTC(),
			Body:         body,
		},
	)
	if err != nil {
		return fmt.Errorf("publish: %w", err)
	}

	// Wait for confirm with timeout.
	select {
	case c, ok := <-confirms:
		if !ok {
			return errors.New("confirm channel closed")
		}
		if !c.Ack {
			return errors.New("broker nack")
		}
		return nil
	case <-publishCtx.Done():
		return errors.New("confirm timeout")
	}
}

// IsReady reports whether the underlying channel is open.
func (rc *RabbitConn) IsReady() bool {
	rc.mu.RLock()
	defer rc.mu.RUnlock()
	return rc.ch != nil && !rc.closed && rc.conn != nil && !rc.conn.IsClosed()
}

// Close gracefully shuts down the connection.
func (rc *RabbitConn) Close() error {
	rc.mu.Lock()
	rc.closed = true
	close(rc.stopCh)
	ch := rc.ch
	conn := rc.conn
	rc.ch = nil
	rc.conn = nil
	rc.mu.Unlock()
	var first error
	if ch != nil {
		if err := ch.Close(); err != nil {
			first = err
		}
	}
	if conn != nil {
		if err := conn.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}
