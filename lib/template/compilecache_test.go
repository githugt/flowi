// SPDX-License-Identifier: Apache-2.0

package template

import (
	"fmt"
	"sync"
	"testing"
)

func TestCompile_should_give_each_caller_its_own_expression_over_one_program(t *testing.T) {
	// Before: every Parse and Check compiled its text again, about thirty times the cost of running it. The cache
	// shares the program, and parse sets src on what it gets, so each caller must get a copy.
	c := NewCache()
	first, err := c.compile("cache_own + 1")
	if err != nil {
		t.Fatal(err)
	}
	first.src = "changed by the first caller"

	second, err := c.compile("cache_own + 1")

	if err != nil {
		t.Fatal(err)
	}
	if second.src != "" || second.program != first.program {
		t.Fatalf("second caller saw src %q, same program %v", second.src, second.program == first.program)
	}
}

func TestCompile_should_not_keep_an_expression_that_does_not_compile(t *testing.T) {
	c := NewCache()
	_, first := c.compile("cache_typo +")
	_, second := c.compile("cache_typo +")

	if first == nil || second == nil || first.Error() != second.Error() {
		t.Fatalf("a typo must fail every time with the same message: %v / %v", first, second)
	}
	c.mu.RLock()
	_, kept := c.m["cache_typo +"]
	c.mu.RUnlock()
	if kept {
		t.Fatal("a failed compile was cached")
	}
}

func TestCompile_should_stay_bounded_when_expressions_never_repeat(t *testing.T) {
	c := NewCache()
	for i := range 3 * maxCompiled {
		if _, err := c.compile(fmt.Sprintf("cache_bound_%d + 1", i)); err != nil {
			t.Fatal(err)
		}
	}

	c.mu.RLock()
	n := len(c.m)
	c.mu.RUnlock()
	if n > maxCompiled {
		t.Fatalf("cache holds %d expressions, limit %d", n, maxCompiled)
	}
}

func TestEval_should_give_the_same_answer_from_many_goroutines_sharing_a_program(t *testing.T) {
	cache := NewCache()
	s := Scope{Values: map[string]any{"item": map[string]any{"id": 7}}}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for g := range 64 {
		wg.Go(func() {
			for range 50 {
				tpl, err := cache.Parse("id-{{item.id}}-{{item.id + 1}}")
				if err != nil {
					errs <- err
					return
				}
				r, err := tpl.Eval(s)
				if err != nil || r.Value != "id-7-8" {
					errs <- fmt.Errorf("goroutine %d: %v: %w", g, r.Value, err)
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestCache_should_not_be_shared_between_owners_and_nil_should_compile_each_time(t *testing.T) {
	// Before: one package-level cache served the whole process, so no owner could drop or bound its own.
	a, b := NewCache(), NewCache()

	if _, err := a.compile("owner_a + 1"); err != nil {
		t.Fatal(err)
	}
	var none *Cache
	if _, err := none.compile("owner_a + 1"); err != nil {
		t.Fatal(err)
	}

	a.mu.RLock()
	_, inA := a.m["owner_a + 1"]
	a.mu.RUnlock()
	b.mu.RLock()
	_, inB := b.m["owner_a + 1"]
	b.mu.RUnlock()
	if !inA || inB {
		t.Fatalf("in a %v, in b %v", inA, inB)
	}
}
