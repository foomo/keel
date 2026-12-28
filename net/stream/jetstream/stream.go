package jetstream

import (
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/pkg/errors"
	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.uber.org/zap"

	"github.com/foomo/keel/log"
	foomosemconv "github.com/foomo/opentelemetry-go/semconv"
)

type (
	// Stream wraps a NATS connection and its JetStream context for a single
	// named stream. Create one with [New].
	Stream struct {
		l                      *zap.Logger
		addr                   string
		js                     nats.JetStreamContext
		conn                   *nats.Conn
		name                   string
		info                   atomic.Pointer[nats.StreamInfo]
		config                 *nats.StreamConfig
		configJSOptions        []nats.JSOpt
		namespace              string
		jsOptions              []nats.JSOpt
		natsOptions            []nats.Option
		reconnectMaxRetries    int
		reconnectTimeout       time.Duration
		reconnectFailedHandler func(error)
	}
	// Option configures a [Stream].
	Option func(*Stream)
	// PublisherOption configures a [Publisher].
	PublisherOption func(*Publisher)
	// SubscriberOption configures a [Subscriber].
	SubscriberOption func(*Subscriber)
)

// WithNamespace sets the namespace prefixed to the subjects of all
// publishers and subscribers created by the stream.
func WithNamespace(v string) Option {
	return func(o *Stream) {
		o.namespace = v
	}
}

// WithReconnectFailedHandler sets the function called when all reconnect
// attempts failed, with an error such as [nats.ErrNoServers]. The connection is
// not usable afterwards. Defaults to a function that panics.
func WithReconnectFailedHandler(v func(error)) Option {
	return func(o *Stream) {
		o.reconnectFailedHandler = v
	}
}

// WithReconnectTimeout sets the delay between reconnect attempts after a
// disconnect error. The first attempt is made without delay. Defaults to
// [nats.DefaultReconnectWait]. With 5 seconds or more, a single failed attempt can
// lose non-durable subscriptions, see [New].
func WithReconnectTimeout(v time.Duration) Option {
	return func(o *Stream) {
		o.reconnectTimeout = v
	}
}

// WithReconnectMaxRetries sets the number of reconnect attempts per server after
// a disconnect error. Zero disables reconnecting, a negative value means no
// limit. Defaults to [nats.DefaultMaxReconnect].
func WithReconnectMaxRetries(v int) Option {
	return func(o *Stream) {
		o.reconnectMaxRetries = v
	}
}

// WithConfig sets the stream configuration used to create or update the
// stream on connect. The config name is overwritten with the stream name.
// opts are passed to the stream management calls.
func WithConfig(v *nats.StreamConfig, opts ...nats.JSOpt) Option {
	return func(o *Stream) {
		o.config = v
		o.configJSOptions = append(o.configJSOptions, opts...)
	}
}

// WithJSOptions appends options used when creating the JetStream context.
func WithJSOptions(v ...nats.JSOpt) Option {
	return func(o *Stream) {
		o.jsOptions = append(o.jsOptions, v...)
	}
}

// WithNatsOptions appends options used when connecting to NATS. They are
// applied after, and may override, the stream's defaults. A [nats.ClosedHandler]
// or [nats.ReconnectHandler] does not replace the recovery of the stream: it is
// called before the stream handles a closed connection, and after the stream is
// configured again on a reconnect.
func WithNatsOptions(v ...nats.Option) Option {
	return func(o *Stream) {
		o.natsOptions = append(o.natsOptions, v...)
	}
}

// PublisherWithPubOpts appends default publish options of the publisher.
func PublisherWithPubOpts(v ...nats.PubOpt) PublisherOption {
	return func(o *Publisher) {
		o.pubOpts = append(o.pubOpts, v...)
	}
}

// PublisherWithMarshal sets the payload encoder. Defaults to [json.Marshal].
func PublisherWithMarshal(marshal MarshalFn) PublisherOption {
	return func(o *Publisher) {
		o.marshal = marshal
	}
}

// PublisherWithHeader sets the header attached to every published message.
func PublisherWithHeader(v nats.Header) PublisherOption {
	return func(o *Publisher) {
		o.header = v
	}
}

// SubscriberWithNamespace overrides the stream's namespace for the
// subscriber's subject.
func SubscriberWithNamespace(v string) SubscriberOption {
	return func(o *Subscriber) {
		o.namespace = v
	}
}

// SubscriberWithSubOpts appends default subscribe options of the subscriber.
func SubscriberWithSubOpts(v ...nats.SubOpt) SubscriberOption {
	return func(o *Subscriber) {
		o.opts = append(o.opts, v...)
	}
}

// SubscriberWithUnmarshal sets the payload decoder. Defaults to
// [json.Unmarshal].
func SubscriberWithUnmarshal(unmarshal UnmarshalFn) SubscriberOption {
	return func(o *Subscriber) {
		o.unmarshal = unmarshal
	}
}

// New connects to the NATS server at addr and returns a [Stream] named
// name. If a config is set via [WithConfig], the stream is created or
// updated, also after a reconnect. On a disconnect error the connection is
// restored according to the reconnect options. It returns an error if the initial
// connect fails.
//
// Subscriptions continue after a reconnect as long as the server still has their
// consumer. It deletes the consumer of a non-durable subscription after about 5
// seconds without a connection; the subscription then stays silent without an
// error. Use [nats.Durable], or a longer [nats.InactiveThreshold], for
// subscriptions that must survive longer interruptions.
func New(l *zap.Logger, name, addr string, opts ...Option) (*Stream, error) {
	stream := &Stream{
		l: log.WithAttributes(l,
			foomosemconv.MessagingSystemNats,
			foomosemconv.MessagingNATSStream(name),
		),
		name: name,
		addr: addr,

		// default reconnect settings
		reconnectMaxRetries: nats.DefaultMaxReconnect,
		reconnectTimeout:    nats.DefaultReconnectWait,
		reconnectFailedHandler: func(e error) {
			panic(e)
		},
	}

	for _, opt := range opts {
		if opt != nil {
			opt(stream)
		}
	}

	// default nats options
	stream.initNatsOptions()

	if stream.config != nil {
		stream.config.Name = name
	}

	// initial connect
	if err := stream.connect(); err != nil {
		return nil, err
	}

	return stream, nil
}

// Addr returns the NATS server address.
func (s *Stream) Addr() string {
	return s.addr
}

// JS returns the JetStream context.
func (s *Stream) JS() nats.JetStreamContext {
	return s.js
}

// Conn returns the NATS connection.
func (s *Stream) Conn() *nats.Conn {
	return s.conn
}

// Name returns the stream name.
func (s *Stream) Name() string {
	return s.name
}

// Info returns the stream info obtained when creating or updating the
// stream, or nil if no config was set.
func (s *Stream) Info() *nats.StreamInfo {
	return s.info.Load()
}

// Publisher returns a [Publisher] for subject using the stream's namespace
// and JSON encoding unless overridden by opts. It is recorded for [Readme], which
// is not safe for concurrent use, also across streams.
func (s *Stream) Publisher(subject string, opts ...PublisherOption) *Publisher {
	pub := &Publisher{
		stream:    s,
		subject:   subject,
		namespace: s.namespace,
		marshal:   json.Marshal,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(pub)
		}
	}

	{ // append to recoreded publishers
		value := publisher{
			Stream:    s.name,
			Namespace: s.namespace,
			Subject:   subject,
		}
		if !slices.ContainsFunc(publishers, func(p publisher) bool {
			return p.Stream == value.Stream && p.Namespace == value.Namespace && p.Subject == value.Subject
		}) {
			publishers = append(publishers, value)
		}
	}

	return pub
}

// Subscriber returns a [Subscriber] for subject using the stream's namespace
// and JSON decoding unless overridden by opts. It is recorded for [Readme], which
// is not safe for concurrent use, also across streams.
func (s *Stream) Subscriber(subject string, opts ...SubscriberOption) *Subscriber {
	sub := &Subscriber{
		stream:    s,
		subject:   subject,
		namespace: s.namespace,
		unmarshal: json.Unmarshal,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(sub)
		}
	}

	{ // append to recoreded publishers
		value := subscriber{
			Stream:    s.name,
			Namespace: s.namespace,
			Subject:   subject,
		}
		if !slices.ContainsFunc(subscribers, func(p subscriber) bool {
			return p.Stream == value.Stream && p.Namespace == value.Namespace && p.Subject == value.Subject
		}) {
			subscribers = append(subscribers, value)
		}
	}

	return sub
}

// Close closes the NATS connection.
func (s *Stream) Close() {
	s.conn.Close()
}

// serverAttrs returns OTel semconv attributes describing the server at
// rawURL. Returns nil if rawURL is empty or cannot be parsed.
func serverAttrs(rawURL string) []attribute.KeyValue {
	addr, port := serverAddrPort(rawURL)
	if addr == "" {
		return nil
	}

	return []attribute.KeyValue{
		semconv.ServerAddress(addr),
		semconv.ServerPort(port),
		semconv.NetworkProtocolName("jetstream"),
	}
}

// serverAddrPort extracts just the address and port from rawURL.
// Returns zero values if parsing fails.
func serverAddrPort(rawURL string) (string, int) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", 0
	}

	port, _ := strconv.Atoi(u.Port())

	return u.Hostname(), port
}

// connect establishes the NATS connection and JetStream context and creates
// or updates the stream if a config is set. NATS reconnects the connection by
// itself, so it is only called once.
func (s *Stream) connect() error {
	// connect nats
	conn, err := nats.Connect(s.addr, s.natsOptions...)
	if urlErr := (*url.Error)(nil); errors.As(err, &urlErr) {
		// the error quotes the addr, which may hold credentials
		return errors.New("failed to parse nats addr")
	} else if err != nil {
		return errors.Wrap(err, "failed to connect to nats")
	}

	l := log.WithAttributes(s.l, serverAttrs(conn.ConnectedUrlRedacted())...)
	l.Debug("jetstream connected")

	// create jet stream
	js, err := s.jetStream(conn)
	if err != nil {
		conn.Close()
		return err
	}

	l.Debug("jetstream created")

	if err := s.configure(js); err != nil {
		conn.Close()
		return err
	}

	l.Info("jetstream configured")

	s.js = js
	s.conn = conn

	return nil
}

// jetStream returns a JetStream context for conn.
func (s *Stream) jetStream(conn *nats.Conn) (nats.JetStreamContext, error) {
	return conn.JetStream(
		append(
			[]nats.JSOpt{
				nats.PublishAsyncErrHandler(func(js nats.JetStream, msg *nats.Msg, err error) {
					log.WithError(s.l, err).Error("nats async publish error")
				}),
			},
			s.jsOptions...,
		)...,
	)
}

// configure creates or updates the stream if a config is set.
func (s *Stream) configure(js nats.JetStreamContext) error {
	if s.config == nil {
		return nil
	}

	if _, err := js.StreamInfo(s.Name(), s.configJSOptions...); errors.Is(err, nats.ErrStreamNotFound) {
		info, err := js.AddStream(s.config, s.configJSOptions...)
		if err != nil {
			return errors.Wrap(err, "failed to add stream")
		}

		s.info.Store(info)
	} else if err != nil {
		return errors.Wrap(err, "failed get stream info")
	} else if info, err := js.UpdateStream(s.config, s.configJSOptions...); err != nil {
		return errors.Wrap(err, "failed to update stream")
	} else {
		s.info.Store(info)
	}

	return nil
}

// reconfigure calls configure after a reconnect, as the server may have lost the
// stream. JetStream may not be available immediately, so it retries like a
// reconnect while conn is connected.
func (s *Stream) reconfigure(conn *nats.Conn) {
	js, err := s.jetStream(conn)
	if err != nil {
		s.reconnectFailedHandler(err)
		return
	}

	for attempt := 1; conn.IsConnected(); attempt++ {
		err := s.configure(js)
		if err == nil {
			return
		}

		log.WithError(s.l, err).Error("failed to configure jetstream after reconnect")

		if s.reconnectMaxRetries >= 0 && attempt >= s.reconnectMaxRetries {
			s.reconnectFailedHandler(err)
			return
		}

		time.Sleep(s.reconnectTimeout)
	}
}

// closed logs why conn was closed and calls the failed handler if NATS gave up
// reconnecting.
func (s *Stream) closed(conn *nats.Conn) {
	err := conn.LastError()
	if err == nil {
		s.l.Info("nats closed")
		return
	}

	log.WithError(s.l, err).Error("nats closed")

	// closed by nats after the last reconnect attempt, not by the user
	if errors.Is(err, nats.ErrNoServers) || errors.Is(err, nats.ErrAuthorization) || errors.Is(err, nats.ErrAuthExpired) {
		s.reconnectFailedHandler(err)
	}
}

// initNatsOptions prepends the default logging, reconnect and timeout options to
// the user supplied NATS options and appends the recovery of the stream.
func (s *Stream) initNatsOptions() {
	natsOpts := append([]nats.Option{
		nats.ErrorHandler(func(conn *nats.Conn, subscription *nats.Subscription, err error) {
			l := log.WithError(s.l, err)
			// subscription is nil for connection-level errors
			if subscription != nil {
				l = log.WithAttributes(l,
					semconv.MessagingDestinationName(subscription.Queue),
					semconv.MessagingDestinationSubscriptionName(subscription.Subject),
				)
			}

			l.Error("nats error")
		}),
		nats.ReconnectErrHandler(func(conn *nats.Conn, err error) {
			log.WithError(s.l, err).Error("nats reconnect failed")
		}),
		nats.DisconnectErrHandler(func(conn *nats.Conn, err error) {
			if err != nil {
				log.WithError(s.l, err).Error("nats disconnected error")
			} else {
				s.l.Info("nats disconnected")
			}
		}),
		nats.MaxReconnects(s.reconnectMaxRetries),
		nats.ReconnectWait(s.reconnectTimeout),
		nats.Timeout(time.Millisecond * 500),
	}, s.natsOptions...)

	// applied last to respect a wait time and keep handlers set by the user
	natsOpts = append(natsOpts, func(o *nats.Options) error {
		userClosed, userReconnected := o.ClosedCB, o.ReconnectedCB

		// the user goes first, as the failed handler panics by default
		o.ClosedCB = func(conn *nats.Conn) {
			if userClosed != nil {
				userClosed(conn)
			}

			s.closed(conn)
		}
		o.ReconnectedCB = func(conn *nats.Conn) {
			s.l.Info("nats reconnected")
			s.reconfigure(conn)

			if userReconnected != nil {
				userReconnected(conn)
			}
		}

		if wait := o.ReconnectWait; o.CustomReconnectDelayCB == nil {
			o.CustomReconnectDelayCB = func(attempts int) time.Duration {
				// first attempt without delay
				if attempts <= 1 {
					return 0
				}

				return wait
			}
		}

		return nil
	})

	s.natsOptions = natsOpts
}
