// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/schemareg"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/template"
)

// extraConfig is the settings of the trace assertions and the Kafka Schema Registry.
type extraConfig struct {
	registryURL     string
	registryHeaders []string
	traceURL        string
	traceBackend    string
	traceHeaders    []string
	traceTimeout    time.Duration
	tracePoll       time.Duration
}

// registryCache holds the Schema Registry clients of one run, so a schema is fetched once per run however many
// requests use it. The zero value is ready to use.
type registryCache struct {
	mu      sync.Mutex
	clients map[string]*schemareg.Client
}

// client is the run's client for this registry and these headers.
func (c *registryCache) client(cfg schemareg.Config) (*schemareg.Client, error) {
	key := cfg.URL + "\x00" + headerKey(cfg.Header)
	c.mu.Lock()
	defer c.mu.Unlock()
	if cl, ok := c.clients[key]; ok {
		return cl, nil
	}
	cl, err := schemareg.New(cfg)
	if err != nil {
		return nil, err
	}
	if c.clients == nil {
		c.clients = map[string]*schemareg.Client{}
	}
	c.clients[key] = cl
	return cl, nil
}

// headerKey is a stable text of the headers, used only as a map key in memory.
func headerKey(h http.Header) string {
	var parts []string
	for name, values := range h {
		parts = append(parts, name+"="+strings.Join(values, ","))
	}
	slices.Sort(parts)
	return strings.Join(parts, "\n")
}

// renderHeaderSetting renders the Name=value entries of a headers setting. A value may read {{secret.name}}: what it
// reads is registered with the masker, and the rendered values are returned in texts so the secret-destination check
// sees what goes out.
func (x *execution) renderHeaderSetting(entries []string) (h http.Header, texts []string, err error) {
	h = http.Header{}
	for _, entry := range entries {
		name, value, ok := strings.Cut(entry, "=")
		if name = strings.TrimSpace(name); !ok || name == "" {
			return nil, nil, fmt.Errorf("the header %q is not written Name=value", entry)
		}
		tpl, err := template.Parse(strings.TrimSpace(value))
		if err != nil {
			return nil, nil, fmt.Errorf("the header %s: %w", name, err)
		}
		res, err := tpl.Eval(x.scope(false))
		if err != nil {
			return nil, nil, fmt.Errorf("the header %s: %w", name, err)
		}
		text := fmt.Sprint(res.Value)
		if res.Tainted {
			x.r.secrets.derived(res.Value)
		}
		h.Add(name, text)
		texts = append(texts, text)
	}
	return h, texts, nil
}

// registryFailure ends the request with a Schema Registry problem.
func (x *execution) registryFailure(detail string) bool {
	x.fail(StatusError, diag.List{diag.New(diag.CodeKafkaRegistry, diag.Location{}, map[string]string{"detail": x.r.secrets.String(detail)})})
	return false
}

// attachSchemaRegistry gives a Kafka request that sets value.format the codec that writes and reads its messages in
// the Schema Registry wire format. It is false (and the request has failed) when the registry is not usable or the
// secrets it would be sent are not allowed to go to it.
func (x *execution) attachSchemaRegistry(b *builtAsync) bool {
	if b.protocol != model.ProtocolKafka {
		return true
	}
	format := strings.ToLower(strings.TrimSpace(b.op.Binding["value.format"]))
	if format == "" {
		return true
	}
	if !slices.Contains([]string{"avro", "protobuf", "json"}, format) {
		return x.registryFailure(fmt.Sprintf("value.format %q is not avro, protobuf or json", format))
	}
	opts := schemareg.WireOptions{Format: format, Subject: b.op.Binding["value.subject"], Message: b.op.Binding["value.message"]}
	if v := b.op.Binding["value.schema_id"]; v != "" {
		id, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || id <= 0 {
			return x.registryFailure(fmt.Sprintf("value.schema_id must be a schema id (a positive number), got %q", v))
		}
		opts.SchemaID = id
	}
	cfg, texts, ok := x.registryConfig(b.op.Binding)
	if !ok || !x.checkSecretDestination(cfg.URL, texts...) {
		return false
	}
	client, err := x.r.registries.client(cfg)
	if err != nil {
		return x.registryFailure(err.Error())
	}
	b.op.Codec = schemareg.NewWire(client, opts)
	return true
}

// registryConfig is where the registry is and how to sign in: the registry.url binding or kafka.registry_url, the
// kafka.registry_headers setting, and registry.username and registry.password as a Basic header.
func (x *execution) registryConfig(binding map[string]string) (schemareg.Config, []string, bool) {
	url := strings.TrimSpace(binding["registry.url"])
	if url == "" {
		url = strings.TrimSpace(x.cfg.extra.registryURL)
	}
	if url == "" {
		x.registryFailure("no registry is set")
		return schemareg.Config{}, nil, false
	}
	header, texts, err := x.renderHeaderSetting(x.cfg.extra.registryHeaders)
	if err != nil {
		x.registryFailure("kafka.registry_headers: " + err.Error())
		return schemareg.Config{}, nil, false
	}
	if user, pass := binding["registry.username"], binding["registry.password"]; user != "" || pass != "" {
		basic := "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
		header.Set("Authorization", basic)
		x.r.secrets.derived(basic)
		texts = append(texts, basic, pass)
	}
	return schemareg.Config{URL: url, Header: header}, texts, true
}

// newExtraConfig reads the trace and registry settings.
func newExtraConfig(r settings.Resolved) extraConfig {
	return extraConfig{
		registryURL: setting[string](r, "kafka.registry_url"), registryHeaders: setting[[]string](r, "kafka.registry_headers"),
		traceURL: setting[string](r, "trace.url"), traceBackend: setting[string](r, "trace.backend"), traceHeaders: setting[[]string](r, "trace.headers"),
		traceTimeout: setting[time.Duration](r, "trace.timeout"), tracePoll: setting[time.Duration](r, "trace.poll_interval"),
	}
}
