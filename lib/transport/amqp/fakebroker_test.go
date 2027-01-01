// SPDX-License-Identifier: Apache-2.0

package amqp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBroker is an in-process AMQP 0-9-1 server with just what the transport uses: PLAIN sign-in, one channel per
// connection, the default exchange and bound queues, publisher confirms, consumers with a prefetch of one, and
// acknowledgements. It speaks the wire protocol, so the real client library talks to it.
type fakeBroker struct {
	addr string
	ln   net.Listener

	mu       sync.Mutex
	queues   map[string][]*fakeMsg
	bindings []fakeBinding
	nextTag  uint64
	nextQ    int
	pending  int // prefetch the next consumer gets
	consumer *fakeConsumer
	unacked  map[uint64]*fakeMsg
	// observed
	published []fakeMsg // everything published, in order
	acks      int
	requeued  int
	// behaviour switches
	user, pass string   // when set, only this sign-in is accepted
	nackAll    bool     // publisher confirms are negative
	reply      *fakeMsg // a message another service sends to the same exchange and key after a publish
	closed     chan struct{}
}

type fakeBinding struct{ queue, exchange, key string }

type fakeMsg struct {
	exchange, key string
	body          []byte
	messageID     string
	typ           string
	contentType   string
	headers       map[string]string
	routingKey    string // the key it was published with, when it sits on a queue bound to an exchange
}

type fakeConsumer struct {
	conn     *fakeConn
	channel  uint16
	tag      string
	queue    string
	prefetch int
}

type fakeConn struct {
	c  net.Conn
	mu sync.Mutex
}

// startFakeBroker listens on a free local port. queues are declared up front.
func startFakeBroker(t *testing.T, queues ...string) *fakeBroker {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := &fakeBroker{ln: ln, addr: ln.Addr().String(), queues: map[string][]*fakeMsg{}, unacked: map[uint64]*fakeMsg{}, closed: make(chan struct{}, 16)}
	for _, q := range queues {
		b.queues[q] = nil
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { b.serve(&fakeConn{c: c}) })
		}
	})
	t.Cleanup(func() {
		_ = ln.Close()
		b.mu.Lock()
		if b.consumer != nil {
			_ = b.consumer.conn.c.Close()
		}
		b.mu.Unlock()
		wg.Wait()
	})
	return b
}

func (b *fakeBroker) url() string { return "amqp://" + b.addr + "/" }

// seed puts a message on a queue, as another publisher would have.
func (b *fakeBroker) seed(queue string, m fakeMsg) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m.key = queue
	b.queues[queue] = append(b.queues[queue], &m)
}

func (b *fakeBroker) queueBodies(queue string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for _, m := range b.queues[queue] {
		out = append(out, string(m.body))
	}
	return out
}

func (b *fakeBroker) stats() (published []fakeMsg, acks, requeued int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]fakeMsg(nil), b.published...), b.acks, b.requeued
}

// waitClosed waits until a client connection has ended and the broker has handled everything the client sent.
func (b *fakeBroker) waitClosed(t *testing.T) {
	t.Helper()
	select {
	case <-b.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection to the fake broker did not end")
	}
}

// --- wire encoding ---

type reader struct {
	b   []byte
	bad bool
}

func (r *reader) take(n int) []byte {
	if len(r.b) < n {
		r.bad = true
		r.b = nil
		return make([]byte, n)
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}
func (r *reader) u8() byte      { return r.take(1)[0] }
func (r *reader) u16() uint16   { return binary.BigEndian.Uint16(r.take(2)) }
func (r *reader) u32() uint32   { return binary.BigEndian.Uint32(r.take(4)) }
func (r *reader) u64() uint64   { return binary.BigEndian.Uint64(r.take(8)) }
func (r *reader) short() string { return string(r.take(int(r.u8()))) }
func (r *reader) long() []byte  { return r.take(int(r.u32())) }

// table reads a field table; string values are kept, others shown as text.
func (r *reader) table() map[string]string {
	t := &reader{b: r.long()}
	out := map[string]string{}
	for len(t.b) > 0 && !t.bad {
		name := t.short()
		out[name] = t.value()
	}
	return out
}

func (r *reader) value() string {
	switch kind := r.u8(); kind {
	case 'S', 'x':
		return string(r.long())
	case 't', 'b', 'B':
		return fmt.Sprint(r.u8())
	case 's', 'u':
		return fmt.Sprint(r.u16())
	case 'I', 'i':
		return fmt.Sprint(r.u32())
	case 'l', 'T':
		return fmt.Sprint(r.u64())
	case 'F':
		return string(r.long())
	default:
		r.bad = true
		return ""
	}
}

type writer struct{ bytes.Buffer }

func (w *writer) u8(v byte)    { w.WriteByte(v) }
func (w *writer) u16(v uint16) { _ = binary.Write(w, binary.BigEndian, v) }
func (w *writer) u32(v uint32) { _ = binary.Write(w, binary.BigEndian, v) }
func (w *writer) u64(v uint64) { _ = binary.Write(w, binary.BigEndian, v) }
func (w *writer) short(s string) {
	w.u8(byte(len(s)))
	w.WriteString(s)
}
func (w *writer) long(b []byte) {
	w.u32(uint32(len(b)))
	w.Write(b)
}
func (w *writer) table(t map[string]string) {
	var in writer
	names := make([]string, 0, len(t))
	for n := range t {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		in.short(n)
		in.u8('S')
		in.long([]byte(t[n]))
	}
	w.long(in.Bytes())
}

const (
	frameMethod = 1
	frameHeader = 2
	frameBody   = 3
)

func (c *fakeConn) frame(kind byte, channel uint16, payload []byte) error {
	var w writer
	w.u8(kind)
	w.u16(channel)
	w.long(payload)
	w.u8(0xCE)
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.c.Write(w.Bytes())
	return err
}

func (c *fakeConn) method(channel, class, method uint16, args []byte) error {
	var w writer
	w.u16(class)
	w.u16(method)
	w.Write(args)
	return c.frame(frameMethod, channel, w.Bytes())
}

func (c *fakeConn) read() (kind byte, channel uint16, payload []byte, err error) {
	head := make([]byte, 7)
	if _, err = io.ReadFull(c.c, head); err != nil {
		return 0, 0, nil, err
	}
	size := binary.BigEndian.Uint32(head[3:])
	payload = make([]byte, size+1)
	if _, err = io.ReadFull(c.c, payload); err != nil {
		return 0, 0, nil, err
	}
	return head[0], binary.BigEndian.Uint16(head[1:3]), payload[:size], nil
}

// --- the connection ---

func (b *fakeBroker) serve(c *fakeConn) {
	defer func() {
		_ = c.c.Close()
		b.mu.Lock()
		if b.consumer != nil && b.consumer.conn == c {
			// what was delivered and never settled goes back to its queue, oldest first, as a real broker does
			tags := make([]uint64, 0, len(b.unacked))
			for tag := range b.unacked {
				tags = append(tags, tag)
			}
			slices.Sort(tags)
			slices.Reverse(tags)
			for _, tag := range tags {
				m := b.unacked[tag]
				b.queues[m.key] = append([]*fakeMsg{m}, b.queues[m.key]...)
			}
			b.unacked = map[uint64]*fakeMsg{}
			b.consumer = nil
		}
		b.mu.Unlock()
		b.closed <- struct{}{}
	}()
	if !b.handshake(c) {
		return
	}
	for {
		kind, ch, payload, err := c.read()
		if err != nil {
			return
		}
		if kind != frameMethod {
			continue // heartbeats
		}
		r := &reader{b: payload}
		class, method := r.u16(), r.u16()
		if !b.handle(c, ch, class, method, r) {
			return
		}
	}
}

func (b *fakeBroker) handshake(c *fakeConn) bool {
	proto := make([]byte, 8)
	if _, err := io.ReadFull(c.c, proto); err != nil || string(proto[:4]) != "AMQP" {
		return false
	}
	var w writer
	w.u8(0)
	w.u8(9)
	w.table(map[string]string{"product": "fake"})
	w.long([]byte("PLAIN"))
	w.long([]byte("en_US"))
	if c.method(0, 10, 10, w.Bytes()) != nil {
		return false
	}
	_, _, payload, err := c.read()
	if err != nil {
		return false
	}
	r := &reader{b: payload}
	r.u16()
	r.u16() // connection.start-ok
	r.table()
	r.short()
	creds := strings.Split(string(r.long()), "\x00") // "", user, password
	if b.user != "" && (len(creds) != 3 || creds[1] != b.user || creds[2] != b.pass) {
		return false // a broker that refuses a sign-in just hangs up
	}
	w = writer{}
	w.u16(0)
	w.u32(131072)
	w.u16(0)
	if c.method(0, 10, 30, w.Bytes()) != nil {
		return false
	}
	for range 2 { // tune-ok, open
		if _, _, _, err := c.read(); err != nil {
			return false
		}
	}
	w = writer{}
	w.short("")
	return c.method(0, 10, 41, w.Bytes()) == nil
}

// handle answers one method; false ends the connection.
func (b *fakeBroker) handle(c *fakeConn, ch, class, method uint16, r *reader) bool {
	var w writer
	switch [2]uint16{class, method} {
	case [2]uint16{10, 50}: // connection.close
		_ = c.method(0, 10, 51, nil)
		return false
	case [2]uint16{20, 10}: // channel.open
		w.long(nil)
		return c.method(ch, 20, 11, w.Bytes()) == nil
	case [2]uint16{20, 40}: // channel.close
		return c.method(ch, 20, 41, nil) == nil
	case [2]uint16{20, 41}: // channel.close-ok (to ours)
		return true
	case [2]uint16{85, 10}: // confirm.select
		return c.method(ch, 85, 11, nil) == nil
	case [2]uint16{50, 10}:
		return b.queueDeclare(c, ch, r)
	case [2]uint16{50, 20}:
		return b.queueBind(c, ch, r)
	case [2]uint16{60, 10}: // basic.qos
		r.u32()
		prefetch := int(r.u16())
		b.mu.Lock()
		b.pending = prefetch // the next consumer's
		b.mu.Unlock()
		return c.method(ch, 60, 11, nil) == nil
	case [2]uint16{60, 20}:
		return b.consume(c, ch, r)
	case [2]uint16{60, 40}:
		return b.publish(c, ch, r)
	case [2]uint16{60, 80}: // basic.ack
		tag := r.u64()
		b.mu.Lock()
		delete(b.unacked, tag)
		b.acks++
		b.mu.Unlock()
		b.dispatch()
	case [2]uint16{60, 120}: // basic.nack
		tag := r.u64()
		requeue := r.u8()&2 != 0
		b.mu.Lock()
		if m, ok := b.unacked[tag]; ok {
			delete(b.unacked, tag)
			if requeue {
				b.queues[m.key] = append([]*fakeMsg{m}, b.queues[m.key]...)
				b.requeued++
			}
		}
		b.mu.Unlock()
	}
	return true
}

func (b *fakeBroker) closeChannel(c *fakeConn, ch, class, method uint16, text string) bool {
	var w writer
	w.u16(404)
	w.short(text)
	w.u16(class)
	w.u16(method)
	return c.method(ch, 20, 40, w.Bytes()) == nil
}

func (b *fakeBroker) queueDeclare(c *fakeConn, ch uint16, r *reader) bool {
	r.u16()
	name := r.short()
	passive := r.u8()&1 != 0
	b.mu.Lock()
	_, exists := b.queues[name]
	switch {
	case name == "":
		b.nextQ++
		name = fmt.Sprintf("amq.gen-%d", b.nextQ)
		b.queues[name] = nil
	case !exists && passive:
		b.mu.Unlock()
		return b.closeChannel(c, ch, 50, 10, fmt.Sprintf("NOT_FOUND - no queue '%s' in vhost '/'", name))
	case !exists:
		b.queues[name] = nil
	}
	count := len(b.queues[name])
	b.mu.Unlock()
	var w writer
	w.short(name)
	w.u32(uint32(count))
	w.u32(0)
	return c.method(ch, 50, 11, w.Bytes()) == nil
}

func (b *fakeBroker) queueBind(c *fakeConn, ch uint16, r *reader) bool {
	r.u16()
	queue, exchange, key := r.short(), r.short(), r.short()
	b.mu.Lock()
	b.bindings = append(b.bindings, fakeBinding{queue: queue, exchange: exchange, key: key})
	b.mu.Unlock()
	return c.method(ch, 50, 21, nil) == nil
}

func (b *fakeBroker) consume(c *fakeConn, ch uint16, r *reader) bool {
	r.u16()
	queue, tag := r.short(), r.short()
	b.mu.Lock()
	if _, ok := b.queues[queue]; !ok {
		b.mu.Unlock()
		return b.closeChannel(c, ch, 60, 20, fmt.Sprintf("NOT_FOUND - no queue '%s' in vhost '/'", queue))
	}
	if tag == "" {
		tag = "ctag-1"
	}
	b.consumer = &fakeConsumer{conn: c, channel: ch, tag: tag, queue: queue, prefetch: b.pending}
	b.mu.Unlock()
	var w writer
	w.short(tag)
	if c.method(ch, 60, 21, w.Bytes()) != nil {
		return false
	}
	b.dispatch()
	return true
}

// publish reads the content that follows basic.publish, routes it and confirms it.
func (b *fakeBroker) publish(c *fakeConn, ch uint16, r *reader) bool {
	r.u16()
	exchange, key := r.short(), r.short()
	_, _, head, err := c.read()
	if err != nil {
		return false
	}
	hr := &reader{b: head}
	hr.u16()
	hr.u16()
	size := hr.u64()
	m := &fakeMsg{exchange: exchange, key: key}
	readProperties(hr, m)
	for uint64(len(m.body)) < size {
		_, _, chunk, err := c.read()
		if err != nil {
			return false
		}
		m.body = append(m.body, chunk...)
	}
	b.mu.Lock()
	b.nextTag++
	tag := b.nextTag
	b.published = append(b.published, *m)
	if !b.nackAll {
		b.route(m)
		if b.reply != nil {
			rep := *b.reply
			rep.exchange, rep.key = exchange, key
			b.route(&rep)
		}
	}
	nack := b.nackAll
	b.mu.Unlock()
	var w writer
	w.u64(tag)
	w.u8(0)
	method := uint16(80)
	if nack {
		method = 120
	}
	if c.method(ch, 60, method, w.Bytes()) != nil {
		return false
	}
	b.dispatch()
	return true
}

// route puts m on the queues its exchange and key lead to. The caller holds the lock.
func (b *fakeBroker) route(m *fakeMsg) {
	if m.exchange == "" {
		if _, ok := b.queues[m.key]; ok {
			cp := *m
			b.queues[m.key] = append(b.queues[m.key], &cp)
		}
		return
	}
	for _, bd := range b.bindings {
		if bd.exchange == m.exchange && bd.key == m.key {
			b.queues[bd.queue] = append(b.queues[bd.queue], &fakeMsg{
				exchange: m.exchange, key: bd.queue, body: m.body, messageID: m.messageID, typ: m.typ,
				contentType: m.contentType, headers: m.headers, routingKey: m.key,
			})
		}
	}
}

// dispatch hands the consumer messages while it is below its prefetch.
func (b *fakeBroker) dispatch() {
	for {
		b.mu.Lock()
		cons := b.consumer
		if cons == nil || len(b.queues[cons.queue]) == 0 || (cons.prefetch > 0 && len(b.unacked) >= cons.prefetch) {
			b.mu.Unlock()
			return
		}
		m := b.queues[cons.queue][0]
		b.queues[cons.queue] = b.queues[cons.queue][1:]
		b.nextTag++
		tag := b.nextTag
		b.unacked[tag] = m
		b.mu.Unlock()
		if cons.conn.deliver(cons, tag, m) != nil {
			return
		}
	}
}

func (c *fakeConn) deliver(cons *fakeConsumer, tag uint64, m *fakeMsg) error {
	var w writer
	w.short(cons.tag)
	w.u64(tag)
	w.u8(0)
	w.short(m.exchange)
	key := m.routingKey
	if key == "" {
		key = m.key
	}
	w.short(key)
	if err := c.method(cons.channel, 60, 60, w.Bytes()); err != nil {
		return err
	}
	var h writer
	h.u16(60)
	h.u16(0)
	h.u64(uint64(len(m.body)))
	writeProperties(&h, m)
	if err := c.frame(frameHeader, cons.channel, h.Bytes()); err != nil {
		return err
	}
	return c.frame(frameBody, cons.channel, m.body)
}

func readProperties(r *reader, m *fakeMsg) {
	flags := r.u16()
	if flags&0x8000 != 0 {
		m.contentType = r.short()
	}
	if flags&0x4000 != 0 {
		r.short()
	}
	if flags&0x2000 != 0 {
		m.headers = r.table()
	}
	if flags&0x1000 != 0 {
		r.u8()
	}
	if flags&0x0800 != 0 {
		r.u8()
	}
	if flags&0x0400 != 0 {
		r.short()
	}
	if flags&0x0200 != 0 {
		r.short()
	}
	if flags&0x0100 != 0 {
		r.short()
	}
	if flags&0x0080 != 0 {
		m.messageID = r.short()
	}
	if flags&0x0040 != 0 {
		r.u64()
	}
	if flags&0x0020 != 0 {
		m.typ = r.short()
	}
}

func writeProperties(w *writer, m *fakeMsg) {
	var flags uint16
	var body writer
	if m.contentType != "" {
		flags |= 0x8000
		body.short(m.contentType)
	}
	if len(m.headers) > 0 {
		flags |= 0x2000
		body.table(m.headers)
	}
	if m.messageID != "" {
		flags |= 0x0080
		body.short(m.messageID)
	}
	if m.typ != "" {
		flags |= 0x0020
		body.short(m.typ)
	}
	w.u16(flags)
	w.Write(body.Bytes())
}
