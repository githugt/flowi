// SPDX-License-Identifier: Apache-2.0

package template

import "sync"

// maxCompiled bounds a Cache. A workspace has a few thousand placeholders at most; the bound only keeps a program
// that generates its own expressions from growing the cache for ever.
const maxCompiled = 4096

// Cache keeps compiled expressions by their source, so a step that runs again (a loop turn, a retry, the next send)
// does not parse and compile the same text again: that cost about thirty times what evaluating it does.
//
// Whoever runs templates owns one (the engine's Deps hold it) and passes it in: through its methods, or in
// Scope.Cache for Check and RenderJSON. The nil *Cache is valid and compiles every time, which is what the
// package-level functions do. A Cache is safe for concurrent use.
//
// Before: the cache was a package-level variable shared by every caller in the process.
type Cache struct {
	mu sync.RWMutex
	m  map[string]expression
}

// NewCache returns an empty Cache.
func NewCache() *Cache { return &Cache{m: make(map[string]expression, 64)} }

// compile returns the compiled form of one expression. The result is a copy of the cached one, so the caller can set
// src on it; the program and the chains are never changed after compiling, and several runs may share them.
func (c *Cache) compile(src string) (*expression, error) {
	if c == nil {
		return compileUncached(src)
	}
	c.mu.RLock()
	hit, ok := c.m[src]
	c.mu.RUnlock()
	if ok {
		return &hit, nil
	}
	e, err := compileUncached(src)
	if err != nil {
		return nil, err // a typo is not kept: it is reported once and fixed
	}
	c.mu.Lock()
	if c.m == nil || len(c.m) >= maxCompiled {
		c.m = make(map[string]expression, 64)
	}
	c.m[src] = *e
	c.mu.Unlock()
	return e, nil
}

// compileCheck is compile for a bare expression (an assert check, a when): a placeholder inside one of its string
// literals is replaced by its value first (see interpolate).
func (c *Cache) compileCheck(src string) (*expression, error) { return c.compile(interpolate(src)) }
