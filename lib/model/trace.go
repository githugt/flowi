// SPDX-License-Identifier: Apache-2.0

package model

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// TraceCheck is one `trace:` entry of a request version: an assertion on the distributed trace the system produced
// for the request, read from the tracing backend after the response. It names a span and says what must hold of the
// spans with that name. Every condition set must hold; with none set, the span must exist.
//
//	trace:
//	  - span: POST /orders
//	    count: 1
//	    max_duration: 200ms
//	    attributes: {http.status_code: 201}
//	  - span: cache.get
//	    exists: false
//	  - no_errors: true
type TraceCheck struct {
	// Span is the span name to look for: exact, or with * standing for any run of characters ("db.*"). Empty means
	// every span, which only no_errors can check.
	Span string
	// Exists says whether a span with that name is there (false: there must be none). Nil: it must exist, unless
	// Count says otherwise.
	Exists *bool
	// Count is how many spans of that name there must be, exactly. Nil: no count is checked.
	Count *int
	// MaxDuration is the longest any span of that name may take ("200ms"). Empty: no limit.
	MaxDuration string
	// Attributes must all equal the value (compared as text) on every span of that name. A resource attribute such as
	// service.name counts as an attribute of its spans.
	Attributes []KeyValue
	// NoErrors says no span of that name (no span at all, when Span is empty) has error status.
	NoErrors bool
}

// MaxDurationValue is MaxDuration as a duration; zero when none is set.
func (c TraceCheck) MaxDurationValue() (time.Duration, error) {
	if strings.TrimSpace(c.MaxDuration) == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(c.MaxDuration))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("max_duration %q is not a duration such as 200ms or 1.5s", c.MaxDuration)
	}
	return d, nil
}

// Validate says what is wrong with the entry: a conflict between its conditions, or one it cannot check. It is nil
// for an entry that can run.
func (c TraceCheck) Validate() error {
	if strings.TrimSpace(c.Span) == "" {
		if c.Exists != nil || c.Count != nil || c.MaxDuration != "" || len(c.Attributes) > 0 || !c.NoErrors {
			return errors.New("without a span, an entry can only say no_errors: true (no span of the trace has error status)")
		}
		return nil
	}
	if c.Count != nil && *c.Count < 0 {
		return fmt.Errorf("count %d cannot be negative", *c.Count)
	}
	if _, err := c.MaxDurationValue(); err != nil {
		return err
	}
	for _, kv := range c.Attributes {
		if strings.TrimSpace(kv.Key) == "" {
			return errors.New("an attribute needs a name")
		}
	}
	return c.checkContradictions()
}

// checkContradictions refuses conditions that ask for no span and for something of that span, or that disagree.
func (c TraceCheck) checkContradictions() error {
	none := c.Exists != nil && !*c.Exists || c.Count != nil && *c.Count == 0
	if none && (c.MaxDuration != "" || len(c.Attributes) > 0) {
		return fmt.Errorf("span %q is expected to be absent, so max_duration and attributes have nothing to check", c.Span)
	}
	if c.Exists != nil && !*c.Exists && c.Count != nil && *c.Count > 0 {
		return fmt.Errorf("span %q cannot be absent (exists: false) and be there %d times (count)", c.Span, *c.Count)
	}
	if c.Exists != nil && *c.Exists && c.Count != nil && *c.Count == 0 {
		return fmt.Errorf("span %q cannot exist (exists: true) and be there 0 times (count)", c.Span)
	}
	return nil
}
