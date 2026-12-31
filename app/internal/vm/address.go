// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"net"
	"net/url"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// AddressKind is the protocol an address speaks, as the Connections screen shows it.
type AddressKind struct {
	ID    string // http, postgres, …; "" when the address does not say
	Label string // "PostgreSQL", "HTTP", "Address"
	port  string // the port meant when the address names none
}

var errNoHost = errors.New("the address names no host and port to try")

// KindOfAddress reads the protocol from the start of an address.
func KindOfAddress(raw string) AddressKind {
	scheme, _, found := strings.Cut(strings.TrimSpace(raw), "://")
	if !found {
		return AddressKind{Label: "Address"}
	}
	switch strings.ToLower(scheme) {
	case "http":
		return AddressKind{"http", "HTTP", "80"}
	case "https":
		return AddressKind{"http", "HTTP", "443"}
	case "ws":
		return AddressKind{"ws", "WebSocket", "80"}
	case "wss":
		return AddressKind{"ws", "WebSocket", "443"}
	case "grpc":
		return AddressKind{"grpc", "gRPC", "80"}
	case "grpcs":
		return AddressKind{"grpc", "gRPC", "443"}
	case "postgres", "postgresql":
		return AddressKind{"postgres", "PostgreSQL", "5432"}
	case "mysql":
		return AddressKind{"mysql", "MySQL", "3306"}
	case "mariadb":
		return AddressKind{"mysql", "MariaDB", "3306"}
	case "redis":
		return AddressKind{"redis", "Redis", "6379"}
	case "rediss":
		return AddressKind{"redis", "Redis", "6380"}
	case "mongodb":
		return AddressKind{"mongodb", "MongoDB", "27017"}
	case "nats":
		return AddressKind{"nats", "NATS", "4222"}
	case "amqp":
		return AddressKind{"amqp", "AMQP", "5672"}
	case "amqps":
		return AddressKind{"amqp", "AMQP", "5671"}
	case "mqtt", "tcp":
		return AddressKind{"mqtt", "MQTT", "1883"}
	case "mqtts", "ssl":
		return AddressKind{"mqtt", "MQTT", "8883"}
	case "kafka":
		return AddressKind{"kafka", "Kafka", "9092"}
	case "sqlite":
		return AddressKind{ID: "sqlite", Label: "SQLite"}
	}
	return AddressKind{Label: "Address"}
}

// ExpandEnv writes the values of an environment into the {{env.name}} of an address. A secret is left as it is written.
func ExpandEnv(raw string, vars []model.EnvVar) string {
	for _, v := range vars {
		if !v.Secret {
			raw = strings.ReplaceAll(raw, "{{env."+v.Name+"}}", v.Value)
		}
	}
	return raw
}

func addressURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "{{") {
		return nil, errors.New("the address holds a value that is only known when a request is sent")
	}
	if !strings.Contains(raw, "://") {
		raw = "//" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return nil, errNoHost
	}
	return u, nil
}

// DialAddress is the host and port an address would be connected to, the first one when it lists several.
func DialAddress(raw string) (string, error) {
	kind := KindOfAddress(raw)
	scheme, rest, found := strings.Cut(strings.TrimSpace(raw), "://")
	if found {
		host, path, _ := strings.Cut(rest, "/")
		if i := strings.LastIndex(host, "@"); i >= 0 {
			host = host[i+1:]
		}
		first, _, _ := strings.Cut(host, ",")
		raw = scheme + "://" + first + "/" + path
	}
	u, err := addressURL(raw)
	if err != nil {
		return "", err
	}
	port := u.Port()
	if port == "" {
		port = kind.port
	}
	if port == "" {
		return "", errNoHost
	}
	return net.JoinHostPort(u.Hostname(), port), nil
}

// SuggestConnectionName is a name for the service at an address: the telling part of its host, or "local-postgres" for
// one on this machine. "" when the address has no host yet.
func SuggestConnectionName(raw string) string {
	u, err := addressURL(raw)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	if host == "localhost" || net.ParseIP(host) != nil {
		kind := KindOfAddress(raw).ID
		if kind == "" {
			kind = "service"
		}
		return "local-" + kind
	}
	for _, part := range strings.Split(host, ".") {
		if part != "www" && part != "api" {
			return strings.ToLower(part)
		}
	}
	return ""
}
