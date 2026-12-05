package nats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

func NewSubscriber(opts ...ClientOpt) *Subscriber {
	p := &Subscriber{}
	p.Init(opts...)
	return p
}

type Subscriber struct {
	Client
}

func (s *Subscriber) Get(bucket, key string, into any) error { return s.retrieve(bucket, key, into) }

func (s *Subscriber) Subscribe(ctx context.Context, subjects ...string) (<-chan string, error) {
	return s.subscribe(ctx, subjects...)
}

// StreamOpts selects the messages SubscribeStream delivers.
type StreamOpts struct {
	// Subjects filter the stream; empty means every subject.
	Subjects []string
	// Start replays from this time; zero replays from the first message.
	Start time.Time
	// NewOnly delivers only messages published after the consumer starts.
	NewOnly bool
	// Follow keeps delivering until ctx is done; otherwise SubscribeStream
	// returns once every message pending at the start has been delivered.
	Follow bool
}

// SubscribeStream reads stream through an ordered consumer, which needs no
// acks and leaves no durable state, and calls handle with each message's
// data. It returns nil when ctx is done, and the first error from handle.
func (s *Subscriber) SubscribeStream(ctx context.Context, stream string, opts StreamOpts, handle func([]byte) error) error {
	return s.subscribeStream(ctx, stream, opts, handle)
}

func (s *Subscriber) retrieve(bucket, key string, into any) error {
	var (
		err   error
		js    jetstream.JetStream
		kv    jetstream.KeyValue
		entry jetstream.KeyValueEntry
	)

	if err = s.ensureConnection(); err != nil {
		return fmt.Errorf("retrieve: not connected: %w", err)
	}

	if js, err = jetstream.New(s.conn); err != nil {
		return fmt.Errorf("retrieve: cannot get jetstream: %w", err)
	}

	if kv, err = js.KeyValue(context.Background(), bucket); err != nil {
		return fmt.Errorf("retrieve: cannot get bucket %q: %w", bucket, err)
	}

	if entry, err = kv.Get(context.Background(), key); err != nil {
		return fmt.Errorf("retrieve: cannot get %q in bucket %q: %w", key, bucket, err)
	}

	if err = json.Unmarshal(entry.Value(), into); err != nil {
		return fmt.Errorf("retrieve: cannot unmarshal %q from bucket %q: %w", key, bucket, err)
	}

	return nil
}

func (s *Subscriber) subscribe(ctx context.Context, subjects ...string) (<-chan string, error) {
	var err error

	streams := s.streams
	if len(subjects) > 0 {
		streams = subjects
	}

	if len(streams) < 1 {
		return nil, fmt.Errorf("subscribe: no stream names")
	}

	if err = s.ensureConnection(); err != nil {
		return nil, fmt.Errorf("subscribe: not connected: %w", err)
	}

	var subscriptions []*nats.Subscription

	for _, stream := range streams {
		var ss *nats.Subscription
		if ss, err = s.conn.SubscribeSync(stream); err != nil {
			break
		}

		subscriptions = append(subscriptions, ss)
	}

	if err != nil {
		for _, ss := range subscriptions {
			if e2 := ss.Unsubscribe(); err != nil && !errors.Is(e2, nats.ErrBadSubscription) {
				err = fmt.Errorf("while rolling back subscriptions because of %w, got: %v", err, e2)
			}
		}

		return nil, fmt.Errorf("subscribe: cannot subscribe: %w", err)
	}

	evt := make(chan string)

	for _, sub := range subscriptions {
		go func(ctx context.Context, ss *nats.Subscription, evt chan<- string) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("panic in subscription goroutine: %v", r)
				}
				_ = ss.Unsubscribe()
			}()

			for {
				select {
				case <-ctx.Done():
					return
				default:
					msg, err := ss.NextMsg(time.Second)
					if err != nil {
						if errors.Is(err, nats.ErrTimeout) {
							continue
						}

						log.Printf("in subscription loop: %v", err)
						return
					}

					if msg.Data != nil {
						evt <- string(msg.Data)
					}
				}
			}
		}(ctx, sub, evt)
	}

	return evt, nil
}

func (s *Subscriber) subscribeStream(ctx context.Context, stream string, opts StreamOpts, handle func([]byte) error) error {
	var (
		err  error
		js   jetstream.JetStream
		cons jetstream.Consumer
		it   jetstream.MessagesContext
	)

	if err = s.ensureConnection(); err != nil {
		return fmt.Errorf("subscribe stream: not connected: %w", err)
	}

	if js, err = jetstream.New(s.conn); err != nil {
		return fmt.Errorf("subscribe stream: cannot get jetstream: %w", err)
	}

	cfg := jetstream.OrderedConsumerConfig{
		FilterSubjects: opts.Subjects,
		DeliverPolicy:  jetstream.DeliverAllPolicy,
	}

	switch {
	case opts.NewOnly:
		cfg.DeliverPolicy = jetstream.DeliverNewPolicy
	case !opts.Start.IsZero():
		start := opts.Start
		cfg.DeliverPolicy = jetstream.DeliverByStartTimePolicy
		cfg.OptStartTime = &start
	}

	if cons, err = js.OrderedConsumer(ctx, stream, cfg); err != nil {
		return fmt.Errorf("subscribe stream: cannot create consumer on %q: %w", stream, err)
	}

	// The server would remove the consumer after its inactive threshold;
	// delete it now rather than leave it behind. Runs after it.Stop below.
	defer func() {
		if info := cons.CachedInfo(); info != nil {
			dctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			_ = js.DeleteConsumer(dctx, stream, info.Name)
		}
	}()

	if it, err = cons.Messages(); err != nil {
		return fmt.Errorf("subscribe stream: cannot consume %q: %w", stream, err)
	}
	defer it.Stop()

	// Messages creates the consumer, so its cached info holds the count of
	// messages pending at creation.
	if info := cons.CachedInfo(); !opts.Follow && info != nil && info.NumPending == 0 {
		return nil
	}

	stop := context.AfterFunc(ctx, it.Stop)
	defer stop()

	for {
		msg, err := it.Next()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			return fmt.Errorf("subscribe stream: reading %q: %w", stream, err)
		}

		if err = handle(msg.Data()); err != nil {
			return err
		}

		if opts.Follow {
			continue
		}

		md, err := msg.Metadata()
		if err != nil {
			return fmt.Errorf("subscribe stream: message metadata: %w", err)
		}

		if md.NumPending == 0 {
			return nil
		}
	}
}
