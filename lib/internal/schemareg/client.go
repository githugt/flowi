// SPDX-License-Identifier: Apache-2.0

package schemareg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// maxResponse bounds a registry answer: a schema is text of a few kilobytes.
	maxResponse = 4 << 20
	// requestTimeout bounds one registry call when the context sets no earlier end.
	requestTimeout = 15 * time.Second
	// maxReferenceDepth bounds how far references of references are followed.
	maxReferenceDepth = 8
)

// Schema types the registry reports.
const (
	TypeAvro     = "AVRO"
	TypeProtobuf = "PROTOBUF"
	TypeJSON     = "JSON"
)

// Config says where the registry is and how to sign in.
type Config struct {
	// URL is the registry's address, for example https://registry.example.com:8081.
	URL string
	// Header is sent with every call (an Authorization header, an API key).
	Header http.Header
	// HTTP is the client to call with; nil makes one with a timeout.
	HTTP *http.Client
}

// Client looks schemas up and remembers them: the schema of an id never changes, and the latest schema of a subject is
// read once, so a run asks the registry once for each. A Client belongs to one run.
type Client struct {
	base   *url.URL
	header http.Header
	http   *http.Client

	mu        sync.Mutex
	byID      map[int]*Schema
	bySubject map[string]*Schema
	calls     int
}

// New checks cfg and returns a client.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("the Schema Registry URL %q is not an http(s) address", cfg.URL)
	}
	c := &Client{base: u, header: cfg.Header.Clone(), http: cfg.HTTP, byID: map[int]*Schema{}, bySubject: map[string]*Schema{}}
	if c.http == nil {
		c.http = &http.Client{Timeout: requestTimeout}
	}
	return c, nil
}

// Calls is how many calls the client has made to the registry (cache hits make none).
func (c *Client) Calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

// Schema is one registered schema.
type Schema struct {
	ID      int
	Type    string // TypeAvro, TypeProtobuf or TypeJSON
	Subject string
	Version int
	Text    string

	deps    []string          // Avro: the referenced schemas, in order
	imports map[string]string // Protobuf: the referenced .proto files by import name

	mu     sync.Mutex
	codecs map[string]Codec
}

type reference struct {
	Name    string `json:"name"`
	Subject string `json:"subject"`
	Version int    `json:"version"`
}

type schemaDoc struct {
	ID         int         `json:"id"`
	Subject    string      `json:"subject"`
	Version    int         `json:"version"`
	SchemaType string      `json:"schemaType"`
	Schema     string      `json:"schema"`
	References []reference `json:"references"`
}

// ByID is the schema registered under id.
func (c *Client) ByID(ctx context.Context, id int) (*Schema, error) {
	c.mu.Lock()
	s, ok := c.byID[id]
	c.mu.Unlock()
	if ok {
		return s, nil
	}
	var doc schemaDoc
	if err := c.get(ctx, "/schemas/ids/"+strconv.Itoa(id), &doc); err != nil {
		return nil, fmt.Errorf("looking up schema %d: %w", id, err)
	}
	doc.ID = id
	s, err := c.build(ctx, doc)
	if err != nil {
		return nil, fmt.Errorf("looking up schema %d: %w", id, err)
	}
	c.mu.Lock()
	c.byID[id] = s
	c.mu.Unlock()
	return s, nil
}

// Latest is the newest schema of subject (by convention "<topic>-value" or "<topic>-key").
func (c *Client) Latest(ctx context.Context, subject string) (*Schema, error) {
	c.mu.Lock()
	s, ok := c.bySubject[subject]
	c.mu.Unlock()
	if ok {
		return s, nil
	}
	var doc schemaDoc
	if err := c.get(ctx, "/subjects/"+url.PathEscape(subject)+"/versions/latest", &doc); err != nil {
		return nil, fmt.Errorf("looking up subject %s: %w", subject, err)
	}
	s, err := c.build(ctx, doc)
	if err != nil {
		return nil, fmt.Errorf("looking up subject %s: %w", subject, err)
	}
	c.mu.Lock()
	c.bySubject[subject] = s
	c.byID[s.ID] = s
	c.mu.Unlock()
	return s, nil
}

func (c *Client) build(ctx context.Context, doc schemaDoc) (*Schema, error) {
	s := &Schema{ID: doc.ID, Type: strings.ToUpper(doc.SchemaType), Subject: doc.Subject, Version: doc.Version, Text: doc.Schema,
		imports: map[string]string{}, codecs: map[string]Codec{}}
	if s.Type == "" {
		s.Type = TypeAvro // the registry leaves the type out for Avro
	}
	if s.Text == "" {
		return nil, errors.New("the registry sent no schema text")
	}
	if err := c.resolve(ctx, s, doc.References, 0, map[string]bool{}); err != nil {
		return nil, err
	}
	return s, nil
}

// resolve fetches what a schema refers to: for Protobuf the imported .proto files, for Avro the schemas that define
// types it uses (dependencies before dependents).
func (c *Client) resolve(ctx context.Context, s *Schema, refs []reference, depth int, seen map[string]bool) error {
	if depth >= maxReferenceDepth {
		return errors.New("the schema's references nest too deeply")
	}
	for _, r := range refs {
		key := r.Subject + "/" + strconv.Itoa(r.Version)
		if seen[key] {
			continue
		}
		seen[key] = true
		var doc schemaDoc
		path := "/subjects/" + url.PathEscape(r.Subject) + "/versions/" + strconv.Itoa(r.Version)
		if err := c.get(ctx, path, &doc); err != nil {
			return fmt.Errorf("reference %s: %w", r.Name, err)
		}
		if err := c.resolve(ctx, s, doc.References, depth+1, seen); err != nil {
			return err
		}
		if s.Type == TypeProtobuf {
			s.imports[r.Name] = doc.Schema
		} else {
			s.deps = append(s.deps, doc.Schema)
		}
	}
	return nil
}

// get calls the registry and reads a JSON answer into out. The registry's own error (error_code, message) is part of
// the error returned.
func (c *Client) get(ctx context.Context, path string, out any) error {
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawPath = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return fmt.Errorf("calling the Schema Registry: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.schemaregistry.v1+json, application/json")
	for name, values := range c.header {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("calling the Schema Registry: %w", scrubURL(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("reading the Schema Registry answer: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return registryError(resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("the Schema Registry answer is not what it should be: %w", err)
	}
	return nil
}

// scrubURL drops the URL net/http puts in its errors: it may carry credentials.
func scrubURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}

func registryError(status int, body []byte) error {
	var e struct {
		Code    int    `json:"error_code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		return fmt.Errorf("the Schema Registry answered %d: %s", status, e.Message)
	}
	return fmt.Errorf("the Schema Registry answered %d", status)
}
