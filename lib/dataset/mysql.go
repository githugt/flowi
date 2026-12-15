// SPDX-License-Identifier: Apache-2.0

package dataset

import (
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/go-sql-driver/mysql"

	"github.com/githugt/flowi/lib/internal/netwatch"
)

// mysqlSource serves MySQL and MariaDB with go-sql-driver/mysql, a pure Go driver. The server is a URL:
// mysql://user:password@host:3306/database?tls=true
func mysqlSource() Source {
	return sqlSource{open: openMySQL, readOnly: true, redact: redactServer}
}

func openMySQL(q Query) (*sql.DB, error) {
	cfg, err := mysqlConfig(q)
	if err != nil {
		return nil, err
	}
	if q.Watch != nil {
		cfg.DialFunc = q.Watch.DialContext(&net.Dialer{Timeout: q.Timeout})
		watchTLS(cfg, q.Watch)
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, fmt.Errorf("preparing the connection: %w", err)
	}
	return sql.OpenDB(connector), nil
}

// mysqlConfig reads the server URL. Only the options named here are accepted: an option the driver does not know as
// one of its own becomes a session variable, and a connection string must not be able to set those.
func mysqlConfig(q Query) (*mysql.Config, error) {
	u, err := url.Parse(q.Server)
	if err != nil || (u.Scheme != "mysql" && u.Scheme != "mariadb") || u.Host == "" {
		return nil, errors.New("the server must be a URL like mysql://user:password@host:3306/database")
	}
	cfg := mysql.NewConfig()
	cfg.User = u.User.Username()
	cfg.Passwd, _ = u.User.Password()
	cfg.Net, cfg.Addr = "tcp", withPort(u.Host)
	cfg.DBName = strings.TrimPrefix(u.Path, "/")
	cfg.Timeout = q.Timeout
	for name, values := range u.Query() {
		if name != "tls" {
			return nil, fmt.Errorf("the option %q is not supported: only tls (true, skip-verify, preferred or false) is", name)
		}
		cfg.TLSConfig = values[0]
	}
	return cfg, nil
}

// watchTLS settles the TLS option into a configuration the watch wraps, as the driver would have settled it: the same
// settings for the same words, so watching changes nothing about the connection.
func watchTLS(cfg *mysql.Config, w *netwatch.Watch) {
	switch cfg.TLSConfig {
	case "true":
		cfg.TLS = &tls.Config{} //nolint:gosec // exactly what the driver makes of tls=true: the Go default floor (TLS 1.2) applies
	case "skip-verify", "preferred":
		cfg.TLS = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // the option the request asked for, as the driver treats it
		cfg.AllowFallbackToPlaintext = cfg.TLSConfig == "preferred"
	default:
		return
	}
	if !cfg.TLS.InsecureSkipVerify {
		cfg.TLS.ServerName, _, _ = net.SplitHostPort(cfg.Addr)
	}
	cfg.TLS = w.TLS(cfg.TLS)
	cfg.TLSConfig = ""
}

func withPort(host string) string {
	if u, err := url.Parse("//" + host); err == nil && u.Port() != "" {
		return host
	}
	return host + ":3306"
}
