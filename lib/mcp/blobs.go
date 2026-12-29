// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"container/list"
	"crypto/rand"
	"encoding/hex"
	"sync"
)

// Limits of the blob store. A payload that does not fit is not kept: the tool says so and says what it did show.
const (
	// MaxBlobBytes is the largest payload kept.
	MaxBlobBytes = 8 << 20
	// MaxBlobsTotal is how much the store holds in all; the least recently used go first.
	MaxBlobsTotal = 64 << 20
)

// Blob is a payload a tool kept for the model to read in slices: a response body, a run report, a document.
type Blob struct {
	Handle      string
	Label       string // what it is, "response of auth/login", shown when it is read
	ContentType string
	Data        []byte
}

// Blobs holds payloads that are too large to hand to the model, in memory only. A handle names one for the length of the
// session; it is gone when the server restarts or the payload was pushed out by newer ones.
type Blobs struct {
	mu    sync.Mutex
	max   int
	each  int
	used  int
	items map[string]*list.Element // handle to element of order
	order *list.List               // front is the most recently used
}

// NewBlobs returns an empty store with the default limits.
func NewBlobs() *Blobs {
	return &Blobs{max: MaxBlobsTotal, each: MaxBlobBytes, items: map[string]*list.Element{}, order: list.New()}
}

// Put keeps data and returns its handle. It reports false when data is over the size of one payload.
func (b *Blobs) Put(label, contentType string, data []byte) (string, bool) {
	if len(data) > b.each {
		return "", false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	blob := &Blob{Handle: newHandle(b.items), Label: label, ContentType: contentType, Data: append([]byte(nil), data...)}
	b.items[blob.Handle] = b.order.PushFront(blob)
	b.used += len(blob.Data)
	for b.used > b.max && b.order.Len() > 1 {
		oldest := b.order.Back()
		old := oldest.Value.(*Blob)
		b.order.Remove(oldest)
		delete(b.items, old.Handle)
		b.used -= len(old.Data)
	}
	return blob.Handle, true
}

// Get returns the payload a handle names, or the failure that says it is gone and how to get it again.
func (b *Blobs) Get(handle string) (*Blob, *Failure) {
	b.mu.Lock()
	defer b.mu.Unlock()
	el, ok := b.items[handle]
	if !ok {
		return nil, Fail(CodeExpiredHandle, "no payload is kept under %q: handles last for one session and the oldest are dropped first; run the tool that returned it again for a new handle", handle)
	}
	b.order.MoveToFront(el)
	return el.Value.(*Blob), nil
}

// Len is how many payloads are kept.
func (b *Blobs) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.order.Len()
}

func newHandle(taken map[string]*list.Element) string {
	for {
		var raw [3]byte
		_, _ = rand.Read(raw[:])
		h := "b_" + hex.EncodeToString(raw[:])
		if _, dup := taken[h]; !dup {
			return h
		}
	}
}
