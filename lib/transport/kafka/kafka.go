// SPDX-License-Identifier: Apache-2.0

// Package kafka is the Kafka transport.
package kafka

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl"
	"github.com/twmb/franz-go/pkg/sasl/plain"
	"github.com/twmb/franz-go/pkg/sasl/scram"

	"github.com/githugt/flowi/lib/transport"
)

const (
	dialTimeout     = 10 * time.Second
	deliveryTimeout = 15 * time.Second
	// commitTimeout bounds the commit that follows a confirmation, made when the run's context may have ended.
	commitTimeout = 10 * time.Second
)

// Transport runs Kafka operations.
type Transport struct{}

// New returns the Kafka transport.
func New() Transport { return Transport{} }

// settings are the binding options, checked before anything connects.
type settings struct {
	key       string
	partition *int32
	group     string
	earliest  bool
	// at is the offset to start from, and since the time, or how long before now (ago); at most one of them is set.
	at        *int64
	since     time.Time
	ago       time.Duration
	mechanism sasl.Mechanism
}

// Run produces to the topic (channel) and reads from it. Binding names: key,
// partition (produce there and read only that partition), group (join a
// consumer group and commit what was read; without one nothing is committed),
// offset (where a read without committed offsets starts: latest, the default;
// earliest; an offset number; a time such as 2027-01-02T10:00:00Z; or how long
// ago, such as -15m), sasl.mechanism (PLAIN, SCRAM-SHA-256, SCRAM-SHA-512),
// username, password.
//
// Without a group the read starts at the end of every partition as it was
// before the produce, so a reply to the message is not missed and records
// that were already there are not returned. The run's own record is skipped.
//
// Goroutine ownership: Run starts one polling goroutine when it reads, stops
// it by cancelling its context, and waits for it before closing the client.
func (Transport) Run(ctx context.Context, op transport.Operation) (transport.Result, error) {
	started := op.Now()
	brokers, useTLS, err := parseServer(op.Server)
	if err != nil {
		return transport.Result{}, err
	}
	cfg, err := parseBinding(op.Binding)
	if err != nil {
		return transport.Result{}, err
	}
	var reader *poller
	if op.Receive != nil {
		reader = &poller{topic: op.Channel, cfg: cfg, codec: op.Codec, now: op.Now()}
	}
	cl, err := newClient(brokers, useTLS, op, cfg, reader)
	if err != nil {
		return transport.Result{}, fmt.Errorf("connecting to %s: %w", op.Server, err)
	}
	defer cl.Close()
	res := transport.Result{}
	if reader != nil {
		if err := reader.start(ctx, cl); err != nil {
			return res, err
		}
		defer reader.stop()
	}
	res.Connect = op.Now().Sub(started)
	var own atomic.Pointer[position]
	if op.Send != nil {
		if res.Sent, err = produce(ctx, cl, op, cfg, &own); err != nil {
			return res, err
		}
	}
	if reader != nil {
		r := *op.Receive
		r.Match = skipOwn(r.Match, &own)
		res.Received, err = transport.Wait(ctx, r, reader.messages, reader.failed)
		switch {
		case r.Confirm != nil && cfg.group != "" && len(res.Received) > 0:
			reader.commitConfirmed(ctx, res.Received, r.Acknowledge(res.Received))
		case err == nil || errors.Is(err, transport.ErrTimeout) || errors.Is(err, transport.ErrTooLarge):
			reader.commit(ctx, res.Received, err == nil)
		}
	}
	res.Total = op.Now().Sub(started)
	return res, err
}

// position identifies a record.
type position struct {
	partition int32
	offset    int64
}

// skipOwn drops the record this run produced; it runs after the produce, so
// the position is known by then.
func skipOwn(next func(transport.Message) (bool, error), own *atomic.Pointer[position]) func(transport.Message) (bool, error) {
	return func(m transport.Message) (bool, error) {
		if p := own.Load(); p != nil && p.partition == m.Partition && p.offset == m.Offset {
			return false, nil
		}
		if next == nil {
			return true, nil
		}
		return next(m)
	}
}

// parseServer reads kafka://h1:9092,h2:9092 (kafkas:// for TLS).
func parseServer(server string) (brokers []string, useTLS bool, err error) {
	scheme, rest, found := strings.Cut(server, "://")
	if !found {
		scheme, rest = "kafka", server // "localhost:9092"
	}
	switch strings.ToLower(scheme) {
	case "kafka":
	case "kafkas":
		useTLS = true
	default:
		return nil, false, fmt.Errorf("kafka cannot use the scheme %q (use kafka or kafkas)", scheme)
	}
	hosts, _, _ := strings.Cut(rest, "/")
	for _, h := range strings.Split(hosts, ",") {
		if h = strings.TrimSpace(h); h != "" {
			brokers = append(brokers, h)
		}
	}
	if len(brokers) == 0 {
		return nil, false, errors.New("the server names no broker")
	}
	return brokers, useTLS, nil
}

func parseBinding(b map[string]string) (settings, error) {
	s := settings{key: b["key"], group: b["group"]}
	if v := b["partition"]; v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 0 {
			return s, fmt.Errorf("binding partition must be a number from 0, got %q", v)
		}
		p := int32(n)
		s.partition = &p
	}
	if err := s.parseOffset(strings.TrimSpace(b["offset"])); err != nil {
		return s, err
	}
	var err error
	s.mechanism, err = mechanism(b)
	return s, err
}

// parseOffset reads the offset binding (see Run).
func (s *settings) parseOffset(v string) error {
	switch v {
	case "", "latest":
		return nil
	case "earliest":
		s.earliest = true
		return nil
	}
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
		s.at = &n
		return nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		s.since = t
		return nil
	}
	if back, ok := strings.CutPrefix(v, "-"); ok {
		if d, err := time.ParseDuration(back); err == nil && d > 0 {
			s.ago = d
			return nil
		}
	}
	return fmt.Errorf("binding offset must be latest, earliest, an offset number, a time such as 2027-01-02T10:00:00Z or how long ago such as -15m, got %q", v)
}

// from is the time to read from, and whether the offset binding names one.
func (s settings) from(now time.Time) (time.Time, bool) {
	if s.ago > 0 {
		return now.Add(-s.ago), true
	}
	return s.since, !s.since.IsZero()
}

func mechanism(b map[string]string) (sasl.Mechanism, error) {
	name := strings.ToUpper(b["sasl.mechanism"])
	if name == "" && b["username"] == "" {
		return nil, nil
	}
	if name == "" {
		name = "PLAIN"
	}
	user, pass := b["username"], b["password"]
	switch name {
	case "PLAIN":
		return plain.Auth{User: user, Pass: pass}.AsMechanism(), nil
	case "SCRAM-SHA-256":
		return scram.Auth{User: user, Pass: pass}.AsSha256Mechanism(), nil
	case "SCRAM-SHA-512":
		return scram.Auth{User: user, Pass: pass}.AsSha512Mechanism(), nil
	}
	return nil, fmt.Errorf("binding sasl.mechanism %q is not supported (use PLAIN, SCRAM-SHA-256 or SCRAM-SHA-512)", name)
}

func newClient(brokers []string, useTLS bool, op transport.Operation, cfg settings, r *poller) (*kgo.Client, error) {
	opts := []kgo.Opt{
		kgo.SeedBrokers(brokers...), kgo.ClientID("flowi"), kgo.DialTimeout(dialTimeout),
		kgo.RecordDeliveryTimeout(deliveryTimeout), kgo.RetryTimeout(deliveryTimeout),
	}
	if op.Watch != nil {
		opts = append(opts, kgo.Dialer(op.Watch.DialContext(&net.Dialer{Timeout: dialTimeout})))
	}
	if useTLS {
		tlsCfg := op.TLS
		if tlsCfg == nil {
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		opts = append(opts, kgo.DialTLSConfig(tlsCfg))
	}
	if op.Send != nil {
		// Like kcat and the Kafka console producer: a send to a topic that does
		// not exist creates it when the broker allows that.
		opts = append(opts, kgo.AllowAutoTopicCreation())
	}
	if cfg.mechanism != nil {
		opts = append(opts, kgo.SASL(cfg.mechanism))
	}
	if cfg.partition != nil {
		opts = append(opts, kgo.RecordPartitioner(kgo.ManualPartitioner()))
	}
	if r != nil && cfg.group != "" {
		opts = append(opts, kgo.ConsumerGroup(cfg.group), kgo.ConsumeTopics(r.topic), kgo.DisableAutoCommit(),
			kgo.ConsumeResetOffset(resetOffset(cfg, r.now)))
	}
	return kgo.NewClient(opts...)
}

// resetOffset is where a consumer group with nothing committed starts.
func resetOffset(cfg settings, now time.Time) kgo.Offset {
	if since, ok := cfg.from(now); ok {
		return kgo.NewOffset().AfterMilli(since.UnixMilli())
	}
	switch {
	case cfg.at != nil:
		return kgo.NewOffset().At(*cfg.at)
	case cfg.earliest:
		return kgo.NewOffset().AtStart()
	}
	return kgo.NewOffset().AtEnd()
}

func produce(ctx context.Context, cl *kgo.Client, op transport.Operation, cfg settings, own *atomic.Pointer[position]) (*transport.Message, error) {
	value := op.Send.Body
	if op.Codec != nil {
		var err error
		if value, err = op.Codec.Encode(ctx, op.Channel, value); err != nil {
			return nil, &transport.CodecError{Err: fmt.Errorf("writing the message for %s: %w", op.Channel, err)}
		}
	}
	rec := &kgo.Record{Topic: op.Channel, Value: value}
	if cfg.key != "" {
		rec.Key = []byte(cfg.key)
	}
	if cfg.partition != nil {
		rec.Partition = *cfg.partition
	}
	for _, h := range op.Send.Headers {
		rec.Headers = append(rec.Headers, kgo.RecordHeader{Key: h.Name, Value: []byte(h.Value)})
	}
	if err := cl.ProduceSync(ctx, rec).FirstErr(); err != nil {
		return nil, fmt.Errorf("producing to %s: %w", op.Channel, err)
	}
	own.Store(&position{partition: rec.Partition, offset: rec.Offset})
	m := *op.Send
	m.Direction, m.At, m.Key, m.Partition, m.Offset = transport.DirectionSent, op.Now(), cfg.key, rec.Partition, rec.Offset
	return &m, nil
}

// poller reads records into messages.
type poller struct {
	topic    string
	now      time.Time // when the run began, which "how long ago" counts from
	cfg      settings
	messages chan transport.Message
	failed   chan error
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	cl       *kgo.Client
	read     []*kgo.Record // the records handed over, for the group commit
	codec    transport.BodyCodec
	mu       sync.Mutex
}

// start positions the consumer and begins polling.
func (p *poller) start(ctx context.Context, cl *kgo.Client) error {
	p.cl = cl
	p.messages, p.failed = make(chan transport.Message), make(chan error, 1)
	if p.cfg.group == "" {
		starts, err := p.startOffsets(ctx, cl)
		if err != nil {
			return err
		}
		cl.AddConsumePartitions(starts)
	}
	pctx, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		p.poll(pctx)
	}()
	return nil
}

// startOffsets is where to read each partition from, decided before the
// produce: the end, or what the offset binding says.
func (p *poller) startOffsets(ctx context.Context, cl *kgo.Client) (map[string]map[int32]kgo.Offset, error) {
	adm := kadm.NewClient(cl)
	list := adm.ListEndOffsets
	switch since, ok := p.cfg.from(p.now); {
	case ok:
		// A partition with nothing that new is listed at its end.
		list = func(ctx context.Context, topics ...string) (kadm.ListedOffsets, error) {
			return adm.ListOffsetsAfterMilli(ctx, since.UnixMilli(), topics...)
		}
	case p.cfg.earliest:
		list = adm.ListStartOffsets
	}
	listed, err := list(ctx, p.topic)
	if err == nil {
		err = listed.Error()
	}
	if err != nil {
		return nil, fmt.Errorf("finding where to read %s: %w", p.topic, err)
	}
	// An offset number is kept to what the partition holds: one outside it would be reset to another place entirely.
	var first kadm.ListedOffsets
	if p.cfg.at != nil {
		if first, err = adm.ListStartOffsets(ctx, p.topic); err == nil {
			err = first.Error()
		}
		if err != nil {
			return nil, fmt.Errorf("finding where to read %s: %w", p.topic, err)
		}
	}
	offsets := map[int32]kgo.Offset{}
	listed.Each(func(o kadm.ListedOffset) {
		if p.cfg.partition == nil || *p.cfg.partition == o.Partition {
			at := o.Offset
			if p.cfg.at != nil {
				start, _ := first.Lookup(p.topic, o.Partition)
				at = min(max(*p.cfg.at, start.Offset), o.Offset)
			}
			offsets[o.Partition] = kgo.NewOffset().At(at)
		}
	})
	if len(offsets) == 0 {
		return nil, fmt.Errorf("topic %s has no matching partition", p.topic)
	}
	return map[string]map[int32]kgo.Offset{p.topic: offsets}, nil
}

func (p *poller) poll(ctx context.Context) {
	for ctx.Err() == nil {
		fetches := p.cl.PollFetches(ctx)
		if ctx.Err() != nil {
			return
		}
		if errs := fetches.Errors(); len(errs) > 0 {
			select {
			case p.failed <- fmt.Errorf("reading %s: %w", errs[0].Topic, errs[0].Err):
			default:
			}
			return
		}
		for _, r := range fetches.Records() {
			// Noted before it is handed over: once the run has what it wants it commits at once, and a
			// record noted only after the hand-over could be missing then, so its offset would never be
			// committed. A record noted but never handed over is harmless: commit keeps only the
			// records the run kept.
			p.mu.Lock()
			p.read = append(p.read, r)
			p.mu.Unlock()
			msg, err := p.decoded(ctx, r)
			if err != nil {
				select {
				case p.failed <- err:
				default:
				}
				return
			}
			select {
			case p.messages <- msg:
			case <-ctx.Done():
				return
			}
		}
	}
}

// decoded is the record as a message, its body run through the operation's codec when it has one.
func (p *poller) decoded(ctx context.Context, r *kgo.Record) (transport.Message, error) {
	m := received(r)
	if p.codec == nil {
		return m, nil
	}
	body, err := p.codec.Decode(ctx, r.Topic, r.Value)
	if err != nil {
		return m, &transport.CodecError{Err: fmt.Errorf("reading the message at %s partition %d offset %d: %w", r.Topic, r.Partition, r.Offset, err)}
	}
	m.Body = body
	return m, nil
}

func received(r *kgo.Record) transport.Message {
	m := transport.Message{Direction: transport.DirectionReceived, At: r.Timestamp, Body: r.Value, Type: r.Topic, Key: string(r.Key), Partition: r.Partition, Offset: r.Offset,
		Headers: []transport.Header{{Name: "topic", Value: r.Topic}}}
	for _, h := range r.Headers {
		m.Headers = append(m.Headers, transport.Header{Name: h.Key, Value: string(h.Value), Carried: true})
	}
	return m
}

// commit records progress for a consumer group: the records the run kept
// (a run that failed commits nothing, so they are read again).
func (p *poller) commit(ctx context.Context, kept []transport.Message, ok bool) {
	if p.cfg.group == "" || !ok || len(kept) == 0 {
		return
	}
	p.mu.Lock()
	var recs []*kgo.Record
	for _, r := range p.read {
		for _, m := range kept {
			if m.Partition == r.Partition && m.Offset == r.Offset {
				recs = append(recs, r)
			}
		}
	}
	p.mu.Unlock()
	if len(recs) > 0 {
		_ = p.cl.CommitRecords(ctx, recs...) // a failed commit only means the next run reads them again
	}
}

// commitConfirmed records progress up to the first message of each partition that was not confirmed: a commit
// covers everything before it, so what follows such a message is read again too.
func (p *poller) commitConfirmed(ctx context.Context, kept []transport.Message, confirmed []bool) {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), commitTimeout)
	defer cancel()
	p.commit(cctx, committable(kept, confirmed), true)
}

// committable are the confirmed messages that come before every unconfirmed one of their partition.
func committable(kept []transport.Message, confirmed []bool) []transport.Message {
	first := map[int32]int64{} // the lowest offset of each partition that was not confirmed
	for i, m := range kept {
		if at, seen := first[m.Partition]; !confirmed[i] && (!seen || m.Offset < at) {
			first[m.Partition] = m.Offset
		}
	}
	var out []transport.Message
	for i, m := range kept {
		if at, seen := first[m.Partition]; confirmed[i] && (!seen || m.Offset < at) {
			out = append(out, m)
		}
	}
	return out
}

func (p *poller) stop() {
	p.cancel()
	p.wg.Wait()
}

// Probe connects to a broker, signs in and asks for the cluster's metadata; no topic is created, read or written.
func (Transport) Probe(ctx context.Context, op transport.Operation) error {
	brokers, useTLS, err := parseServer(op.Server)
	if err != nil {
		return err
	}
	cfg, err := parseBinding(op.Binding)
	if err != nil {
		return err
	}
	op.Send = nil // a probe must not ask the broker to create topics
	cl, err := newClient(brokers, useTLS, op, cfg, nil)
	if err != nil {
		return fmt.Errorf("connecting to %s: %w", op.Server, err)
	}
	defer cl.Close()
	if err := cl.Ping(ctx); err != nil {
		return fmt.Errorf("connecting to %s: %w", op.Server, err)
	}
	return nil
}
