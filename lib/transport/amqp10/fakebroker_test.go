// SPDX-License-Identifier: Apache-2.0

package amqp10

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBroker is an in-process AMQP 1.0 server with just what the transport uses: SASL PLAIN, one session, sender and
// receiver links to named queues, credit, settlement and detach. It speaks the wire protocol, so the real client
// library talks to it. Messages sent to an address wait there for a receiver of that address.
type fakeBroker struct {
	addr string
	ln   net.Listener

	mu        sync.Mutex
	queues    map[string][]*fakeMsg
	received  []fakeMsg           // everything the broker was sent, in order
	accepted  int                 // messages receivers settled as accepted
	unsettled map[uint32]*fakeMsg // handed to a receiver and not settled yet, by delivery id
	links     map[uint32]*fakeLink
	nextID    uint32 // delivery id of the next transfer to a receiver
	nextIn    uint32 // next transfer id expected from the client
	// behaviour switches
	user, pass string   // when set, SASL PLAIN is required with this sign-in
	reject     bool     // transfers are settled as rejected
	refuse     string   // an address whose links are refused with not-found
	reply      *fakeMsg // a message another service sends to the same address after a transfer
	closed     chan struct{}
}

type fakeLink struct {
	conn          *fakeConn
	handle        uint32
	address       string
	toClient      bool   // the client receives on this link
	limit         uint32 // transfers to the client may continue up to this count (delivery-count + link-credit)
	sent          uint32
	initialClient uint32 // the client's initial delivery count, for a link it sends on
}

type fakeMsg struct {
	address     string
	body        []byte
	messageID   string
	subject     string
	contentType string
	props       map[string]string
	durable     bool
	ttl         uint32
}

type fakeConn struct {
	c  net.Conn
	mu sync.Mutex
}

func startFakeBroker(t *testing.T, queues ...string) *fakeBroker {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := &fakeBroker{ln: ln, addr: ln.Addr().String(), queues: map[string][]*fakeMsg{}, links: map[uint32]*fakeLink{}, closed: make(chan struct{}, 16)}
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
		for _, l := range b.links {
			_ = l.conn.c.Close()
		}
		b.mu.Unlock()
		wg.Wait()
	})
	return b
}

func (b *fakeBroker) url() string { return "amqp://" + b.addr }

func (b *fakeBroker) seed(address string, m fakeMsg) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m.address = address
	b.queues[address] = append(b.queues[address], &m)
}

func (b *fakeBroker) queueBodies(address string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []string
	for _, m := range b.queues[address] {
		out = append(out, string(m.body))
	}
	return out
}

func (b *fakeBroker) stats() (received []fakeMsg, accepted int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]fakeMsg(nil), b.received...), b.accepted
}

func (b *fakeBroker) waitClosed(t *testing.T) {
	t.Helper()
	select {
	case <-b.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection to the fake broker did not end")
	}
}

// --- AMQP 1.0 types: the few the performatives and messages use ---

type (
	sym    string
	ubyte  byte
	ushort uint16
	raw    []byte // already encoded
	// described is a described list: a performative or a section.
	described struct {
		code   uint64
		fields []any
	}
	// value is a decoded described value.
	value struct {
		code uint64
		val  any
	}
)

func encode(v any) []byte {
	var w bytes.Buffer
	switch t := v.(type) {
	case nil:
		w.WriteByte(0x40)
	case bool:
		w.WriteByte(0x56)
		if t {
			w.WriteByte(1)
		} else {
			w.WriteByte(0)
		}
	case ubyte:
		w.Write([]byte{0x50, byte(t)})
	case ushort:
		w.WriteByte(0x60)
		_ = binary.Write(&w, binary.BigEndian, uint16(t))
	case uint32:
		w.WriteByte(0x70)
		_ = binary.Write(&w, binary.BigEndian, t)
	case uint64:
		w.WriteByte(0x80)
		_ = binary.Write(&w, binary.BigEndian, t)
	case string:
		w.WriteByte(0xB1)
		_ = binary.Write(&w, binary.BigEndian, uint32(len(t)))
		w.WriteString(t)
	case sym:
		w.WriteByte(0xB3)
		_ = binary.Write(&w, binary.BigEndian, uint32(len(t)))
		w.WriteString(string(t))
	case []byte:
		w.WriteByte(0xB0)
		_ = binary.Write(&w, binary.BigEndian, uint32(len(t)))
		w.Write(t)
	case raw:
		w.Write(t)
	case []sym: // an array of symbols
		w.WriteByte(0xF0)
		var body bytes.Buffer
		body.WriteByte(0xB3)
		for _, s := range t {
			_ = binary.Write(&body, binary.BigEndian, uint32(len(s)))
			body.WriteString(string(s))
		}
		_ = binary.Write(&w, binary.BigEndian, uint32(body.Len()+4))
		_ = binary.Write(&w, binary.BigEndian, uint32(len(t)))
		w.Write(body.Bytes())
	case map[string]string:
		var body bytes.Buffer
		for k, val := range t {
			body.Write(encode(k))
			body.Write(encode(val))
		}
		w.WriteByte(0xD1)
		_ = binary.Write(&w, binary.BigEndian, uint32(body.Len()+4))
		_ = binary.Write(&w, binary.BigEndian, uint32(len(t)*2))
		w.Write(body.Bytes())
	case described:
		w.Write([]byte{0x00, 0x53, byte(t.code)}) // a small ulong descriptor
		var body bytes.Buffer
		for _, f := range t.fields {
			body.Write(encode(f))
		}
		w.WriteByte(0xD0)
		_ = binary.Write(&w, binary.BigEndian, uint32(body.Len()+4))
		_ = binary.Write(&w, binary.BigEndian, uint32(len(t.fields)))
		w.Write(body.Bytes())
	case value:
		w.Write([]byte{0x00, 0x53, byte(t.code)})
		w.Write(encode(t.val))
	default:
		panic(fmt.Sprintf("fake broker cannot encode %T", v))
	}
	return w.Bytes()
}

// decode reads one value; unsigned numbers are uint64, signed int64, strings and symbols string, binary []byte, lists
// and arrays []any, maps map[string]any, described values value.
func decode(b []byte) (any, []byte) {
	if len(b) == 0 {
		return nil, nil
	}
	code, b := b[0], b[1:]
	u := func(n int) uint64 {
		var v uint64
		for _, x := range b[:n] {
			v = v<<8 | uint64(x)
		}
		b = b[n:]
		return v
	}
	switch code {
	case 0x00:
		d, rest := decode(b)
		v, rest := decode(rest)
		c, _ := d.(uint64)
		return value{code: c, val: v}, rest
	case 0x40, 0x45:
		if code == 0x45 {
			return []any{}, b
		}
		return nil, b
	case 0x41:
		return true, b
	case 0x42:
		return false, b
	case 0x43, 0x44:
		return uint64(0), b
	case 0x56:
		return u(1) != 0, b
	case 0x50, 0x52, 0x53:
		v := u(1)
		return v, b
	case 0x60:
		v := u(2)
		return v, b
	case 0x70:
		v := u(4)
		return v, b
	case 0x80, 0x83:
		v := u(8)
		return v, b
	case 0x51, 0x54, 0x55:
		v := u(1)
		return int64(int8(v)), b
	case 0x61:
		v := u(2)
		return int64(int16(v)), b
	case 0x71:
		v := u(4)
		return int64(int32(v)), b
	case 0x81:
		v := u(8)
		return int64(v), b
	case 0xA0, 0xA1, 0xA3, 0xB0, 0xB1, 0xB3:
		n := int(u(map[bool]int{true: 1, false: 4}[code < 0xB0]))
		data := append([]byte(nil), b[:n]...)
		b = b[n:]
		if code == 0xA0 || code == 0xB0 {
			return data, b
		}
		return string(data), b
	case 0xC0, 0xC1, 0xD0, 0xD1, 0xE0, 0xF0:
		width := map[bool]int{true: 1, false: 4}[code < 0xD0 || code == 0xE0]
		size := int(u(width))
		body := b[:size]
		b = b[size:]
		count := 0
		for _, x := range body[:width] {
			count = count<<8 | int(x)
		}
		body = body[width:]
		if code == 0xE0 || code == 0xF0 {
			ctor := body[0]
			body = body[1:]
			var out []any
			for range count {
				body = append([]byte{ctor}, body...)
				var v any
				v, body = decode(body)
				out = append(out, v)
			}
			return out, b
		}
		if code == 0xC1 || code == 0xD1 {
			m := map[string]any{}
			for range count / 2 {
				var k, v any
				k, body = decode(body)
				v, body = decode(body)
				m[fmt.Sprint(k)] = v
			}
			return m, b
		}
		out := make([]any, 0, count)
		for range count {
			var v any
			v, body = decode(body)
			out = append(out, v)
		}
		return out, b
	}
	panic(fmt.Sprintf("fake broker cannot decode format code %#x", code))
}

func field(fields any, i int) any {
	l, _ := fields.([]any)
	if i < len(l) {
		return l[i]
	}
	return nil
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asUint(v any) uint32 {
	u, _ := v.(uint64)
	return uint32(u)
}

// --- frames ---

func (c *fakeConn) send(kind byte, channel uint16, body []byte) error {
	var w bytes.Buffer
	_ = binary.Write(&w, binary.BigEndian, uint32(8+len(body)))
	w.Write([]byte{2, kind})
	_ = binary.Write(&w, binary.BigEndian, channel)
	w.Write(body)
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.c.Write(w.Bytes())
	return err
}

func (c *fakeConn) perform(code uint64, fields ...any) error {
	return c.send(0, 0, encode(described{code: code, fields: fields}))
}

func (c *fakeConn) read() (kind byte, body []byte, err error) {
	head := make([]byte, 8)
	if _, err = io.ReadFull(c.c, head); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(head)
	body = make([]byte, size-8)
	if _, err = io.ReadFull(c.c, body); err != nil {
		return 0, nil, err
	}
	return head[5], body[(int(head[4])-2)*4:], nil
}

// next reads frames until one carries a performative (an empty frame is only a keep-alive).
func (c *fakeConn) next() (value, []byte, error) {
	for {
		_, body, err := c.read()
		if err != nil {
			return value{}, nil, err
		}
		if len(body) == 0 {
			continue
		}
		v, rest := decode(body)
		p, _ := v.(value)
		return p, rest, nil
	}
}

const (
	pOpen, pBegin, pAttach, pFlow, pTransfer, pDisposition, pDetach, pEnd, pClose = 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18
	sMechanisms, sInit, sOutcome                                                  = 0x40, 0x41, 0x44
	sectProperties, sectAppProps, sectData, sectValue, sectHeader                 = 0x73, 0x74, 0x75, 0x77, 0x70
	outAccepted, outRejected                                                      = 0x24, 0x25
	termSource, termTarget                                                        = 0x28, 0x29
)

// --- the connection ---

func (b *fakeBroker) serve(c *fakeConn) {
	defer func() {
		_ = c.c.Close()
		b.mu.Lock()
		for h, l := range b.links {
			if l.conn == c {
				delete(b.links, h)
			}
		}
		b.mu.Unlock()
		b.requeueUnsettled()
		b.closed <- struct{}{}
	}()
	if !b.handshake(c) {
		return
	}
	for {
		p, payload, err := c.next()
		if err != nil {
			return
		}
		if !b.handle(c, p, payload) {
			return
		}
	}
}

const (
	saslHeader = "AMQP\x03\x01\x00\x00"
	amqpHeader = "AMQP\x00\x01\x00\x00"
)

func (b *fakeBroker) handshake(c *fakeConn) bool {
	head := make([]byte, 8)
	if _, err := io.ReadFull(c.c, head); err != nil {
		return false
	}
	if string(head) == saslHeader {
		if _, err := c.c.Write([]byte(saslHeader)); err != nil {
			return false
		}
		if c.send(1, 0, encode(described{code: sMechanisms, fields: []any{[]sym{"PLAIN", "ANONYMOUS"}}})) != nil {
			return false
		}
		_, body, err := c.read()
		if err != nil {
			return false
		}
		v, _ := decode(body)
		init, _ := v.(value)
		response, _ := field(init.val, 1).([]byte)
		creds := strings.Split(string(response), "\x00") // "", user, password
		ok := b.user == "" || (len(creds) == 3 && creds[1] == b.user && creds[2] == b.pass)
		code := ubyte(0)
		if !ok {
			code = 1
		}
		if c.send(1, 0, encode(described{code: sOutcome, fields: []any{code}})) != nil || !ok {
			return false
		}
		if _, err := io.ReadFull(c.c, head); err != nil {
			return false
		}
	} else if b.user != "" {
		return false // a broker that needs a sign-in does not talk to a client that offers none
	}
	if string(head) != amqpHeader {
		return false
	}
	_, err := c.c.Write([]byte(amqpHeader))
	return err == nil
}

// handle answers one performative; false ends the connection.
func (b *fakeBroker) handle(c *fakeConn, p value, payload []byte) bool {
	f := p.val
	switch p.code {
	case pOpen:
		return c.perform(pOpen, "fake-broker", nil, uint32(65536)) == nil
	case pBegin:
		b.mu.Lock()
		b.nextIn = asUint(field(f, 1))
		b.mu.Unlock()
		return c.perform(pBegin, ushort(0), uint32(0), uint32(65535), uint32(65535)) == nil
	case pAttach:
		return b.attach(c, f)
	case pFlow:
		return b.flow(f)
	case pTransfer:
		return b.transfer(c, f, payload)
	case pDisposition:
		b.mu.Lock()
		st, _ := field(f, 4).(value)
		first := asUint(field(f, 1))
		last := first
		if field(f, 2) != nil {
			last = asUint(field(f, 2))
		}
		if st.code == outAccepted {
			b.accepted += int(last-first) + 1
		}
		if field(f, 0) == true { // from the receiver: accepted is gone, anything else goes back
			for id := last; ; id-- {
				if m, ok := b.unsettled[id]; ok {
					delete(b.unsettled, id)
					if st.code != outAccepted {
						b.requeue(m)
					}
				}
				if id == first {
					break
				}
			}
		}
		b.mu.Unlock()
	case pDetach:
		h := asUint(field(f, 0))
		b.mu.Lock()
		delete(b.links, h)
		b.mu.Unlock()
		return c.perform(pDetach, h, true) == nil
	case pEnd:
		return c.perform(pEnd) == nil
	case pClose:
		_ = c.perform(pClose)
		return false
	}
	return true
}

func (b *fakeBroker) attach(c *fakeConn, f any) bool {
	name, handle := asString(field(f, 0)), asUint(field(f, 1))
	clientReceives := field(f, 2) == true
	src, _ := field(f, 5).(value)
	tgt, _ := field(f, 6).(value)
	address := asString(field(src.val, 0))
	if !clientReceives {
		address = asString(field(tgt.val, 0))
	}
	if address != "" && address == b.refuse {
		// no terminus, then a detach that says why
		if c.perform(pAttach, name, handle, !clientReceives, nil, nil, nil, nil) != nil {
			return false
		}
		return c.perform(pDetach, handle, true, described{code: 0x1D, fields: []any{sym("amqp:not-found"), "no such address " + address}}) == nil
	}
	l := &fakeLink{conn: c, handle: handle, address: address, toClient: clientReceives, initialClient: asUint(field(f, 9))}
	b.mu.Lock()
	b.links[handle] = l
	b.mu.Unlock()
	terminus := func(code uint64) described { return described{code: code, fields: []any{address}} }
	if clientReceives {
		// the broker is the sender: it echoes the termini and starts counting at zero
		if c.perform(pAttach, name, handle, false, nil, nil, terminus(termSource), terminus(termTarget), nil, nil, uint32(0), uint64(0)) != nil {
			return false
		}
		return true
	}
	if c.perform(pAttach, name, handle, true, nil, nil, terminus(termSource), terminus(termTarget), nil, nil, nil, uint64(0)) != nil {
		return false
	}
	b.mu.Lock()
	next := b.nextIn
	b.mu.Unlock()
	return c.perform(pFlow, next, uint32(65535), uint32(0), uint32(65535), handle, l.initialClient, uint32(100)) == nil
}

func (b *fakeBroker) flow(f any) bool {
	handle, ok := field(f, 4).(uint64)
	if !ok {
		return true // a session-level flow
	}
	b.mu.Lock()
	l := b.links[uint32(handle)]
	if l != nil && l.toClient {
		l.limit = asUint(field(f, 5)) + asUint(field(f, 6))
	}
	b.mu.Unlock()
	b.dispatch()
	return true
}

// transfer takes a message from a sending client, settles it and puts it on its address.
func (b *fakeBroker) transfer(c *fakeConn, f any, payload []byte) bool {
	handle := asUint(field(f, 0))
	id := asUint(field(f, 1))
	settled := field(f, 4) == true
	m := parseMessage(payload)
	b.mu.Lock()
	l := b.links[handle]
	if l != nil {
		m.address = l.address
	}
	b.nextIn++
	b.received = append(b.received, *m)
	if !b.reject && l != nil {
		cp := *m
		b.queues[l.address] = append(b.queues[l.address], &cp)
		if b.reply != nil {
			rep := *b.reply
			rep.address = l.address
			b.queues[l.address] = append(b.queues[l.address], &rep)
		}
	}
	reject := b.reject
	b.mu.Unlock()
	if !settled {
		state := any(described{code: outAccepted})
		if reject {
			state = described{code: outRejected, fields: []any{described{code: 0x1D, fields: []any{sym("amqp:unauthorized-access"), "not allowed"}}}}
		}
		if c.perform(pDisposition, true, id, id, true, state) != nil {
			return false
		}
	}
	b.dispatch()
	return true
}

// requeue puts a message back at the head of its address; b.mu is held.
func (b *fakeBroker) requeue(m *fakeMsg) {
	b.queues[m.address] = append([]*fakeMsg{m}, b.queues[m.address]...)
}

// requeueUnsettled gives back what receivers never settled, oldest first, as a broker does when they go.
func (b *fakeBroker) requeueUnsettled() {
	b.mu.Lock()
	defer b.mu.Unlock()
	ids := make([]uint32, 0, len(b.unsettled))
	for id := range b.unsettled {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	slices.Reverse(ids)
	for _, id := range ids {
		b.requeue(b.unsettled[id])
		delete(b.unsettled, id)
	}
}

// dispatch hands the receivers messages while they have credit.
func (b *fakeBroker) dispatch() {
	for {
		b.mu.Lock()
		var link *fakeLink
		for _, l := range b.links {
			if l.toClient && l.sent < l.limit && len(b.queues[l.address]) > 0 {
				link = l
				break
			}
		}
		if link == nil {
			b.mu.Unlock()
			return
		}
		m := b.queues[link.address][0]
		b.queues[link.address] = b.queues[link.address][1:]
		link.sent++
		id := b.nextID
		b.nextID++
		if b.unsettled == nil {
			b.unsettled = map[uint32]*fakeMsg{}
		}
		b.unsettled[id] = m
		b.mu.Unlock()
		tag := []byte{byte(id)}
		fr := encode(described{code: pTransfer, fields: []any{link.handle, id, tag, uint32(0), false}})
		if link.conn.send(0, 0, append(fr, messageBytes(m)...)) != nil {
			return
		}
	}
}

// --- messages ---

func messageBytes(m *fakeMsg) []byte {
	var out []byte
	if m.durable || m.ttl > 0 {
		var ttl any
		if m.ttl > 0 {
			ttl = m.ttl
		}
		out = append(out, encode(described{code: sectHeader, fields: []any{m.durable, nil, nil, ttl}})...)
	}
	props := []any{nil, nil, nil, nil, nil, nil}
	if m.messageID != "" {
		props[0] = m.messageID
	}
	if m.subject != "" {
		props[3] = m.subject
	}
	if m.contentType != "" {
		props = append(props, sym(m.contentType))
	}
	out = append(out, encode(described{code: sectProperties, fields: props})...)
	if len(m.props) > 0 {
		out = append(out, encode(value{code: sectAppProps, val: m.props})...)
	}
	return append(out, encode(value{code: sectData, val: m.body})...)
}

func parseMessage(b []byte) *fakeMsg {
	m := &fakeMsg{props: map[string]string{}}
	for len(b) > 0 {
		var v any
		v, b = decode(b)
		s, _ := v.(value)
		switch s.code {
		case sectHeader:
			m.durable = field(s.val, 0) == true
			m.ttl = asUint(field(s.val, 2))
		case sectProperties:
			m.messageID = asString(field(s.val, 0))
			m.subject = asString(field(s.val, 3))
			m.contentType = asString(field(s.val, 6))
		case sectAppProps:
			kv, _ := s.val.(map[string]any)
			for k, val := range kv {
				m.props[k] = fmt.Sprint(val)
			}
		case sectData:
			body, _ := s.val.([]byte)
			m.body = append(m.body, body...)
		case sectValue:
			m.body = []byte(asString(s.val))
		}
	}
	return m
}
