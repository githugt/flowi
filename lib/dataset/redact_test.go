// SPDX-License-Identifier: Apache-2.0

package dataset

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRedactServer_should_hide_what_a_connection_string_holds_in_an_error(t *testing.T) {
	server := "postgres://app-user:s3cr3t-pw@db.internal.example:5433/ledger?sslmode=disable"
	cause := errors.New(`failed to connect to user=app-user database=ledger: db.internal.example:5433 (10.1.2.3): password "s3cr3t-pw" is wrong`)

	got := redactServer(cause, server).Error()

	for _, hidden := range []string{"app-user", "s3cr3t-pw", "ledger", "db.internal.example", "5433"} {
		if strings.Contains(got, hidden) {
			t.Errorf("%q is in %q", hidden, got)
		}
	}
	if !strings.Contains(got, "failed to connect") || !strings.Contains(got, "is wrong") {
		t.Errorf("the rest of the message was lost: %q", got)
	}
}

func TestRedactServer_should_leave_the_cause_to_errors_Is(t *testing.T) {
	cause := errors.New("down")

	got := redactServer(cause, "mysql://u:p@h/db")

	if !errors.Is(got, cause) {
		t.Fatal("the cause is hidden from errors.Is")
	}
}

func TestRedactServer_should_not_mangle_a_message_for_short_parts(t *testing.T) {
	got := redactServer(errors.New("a connection to db failed at 5"), "mysql://a:b@c:5/d").Error()

	if got != "a connection to db failed at 5" {
		t.Fatalf("got %q", got)
	}
}

func TestRedactServer_Given_a_server_that_is_not_a_url_should_keep_the_message(t *testing.T) {
	got := redactServer(errors.New("unable to open database file"), "shop.db").Error()

	if got != "unable to open database file" {
		t.Fatalf("got %q", got)
	}
}

func TestRedactServer_should_hide_a_whole_key_value_connection_string(t *testing.T) {
	server := "host=db.private user=reader password=pw-1234567 dbname=books"

	got := redactServer(errors.New("could not use "+server), server).Error()

	if strings.Contains(got, "pw-1234567") || strings.Contains(got, "db.private") {
		t.Fatalf("got %q", got)
	}
}

// Before: every dataset request had its error run through redactServer, so a data-file or SQLite path was treated as a
// connection string and the whole path of "the path … is outside the collection folder" read "***".
func TestRegistry_Run_Given_a_file_path_outside_the_collection_When_queried_Then_the_error_shows_the_path(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside", "customers")
	tests := []struct{ driver, server string }{
		{"csv", outside + ".csv"},
		{"xlsx", outside + ".xlsx"},
		{"parquet", outside + ".parquet"},
		{"sqlite", outside + ".db"},
		{"sqlite", "sqlite://" + outside + ".db"},
	}
	for _, tt := range tests {
		t.Run(tt.driver+" "+filepath.Ext(tt.server), func(t *testing.T) {
			q := Query{Driver: tt.driver, Server: tt.server, Root: root, Statement: "SELECT 1"}

			_, err := Default().Run(context.Background(), q)

			if err == nil || !strings.Contains(err.Error(), "outside the collection folder") {
				t.Fatalf("err %v, want the outside-the-collection error", err)
			}
			if strings.Contains(err.Error(), hidden) || !strings.Contains(err.Error(), tt.server) {
				t.Fatalf("the path is not in %q", err)
			}
		})
	}
}

// Before: the password of a network database was hidden only because redaction ran for every request; now it runs for
// the network sources only, so this pins that they still hide it.
func TestRegistry_Run_Given_a_network_database_that_is_down_When_queried_Then_the_error_hides_the_credentials(t *testing.T) {
	for _, driver := range []string{"mysql", "mariadb"} {
		t.Run(driver, func(t *testing.T) {
			q := Query{Driver: driver, Server: driver + "://app-user:pw-not-real@127.0.0.1:1/ledger", Statement: "SELECT 1", Timeout: 5 * time.Second}

			_, err := Default().Run(context.Background(), q)

			if err == nil {
				t.Fatal("want an error: nothing listens on port 1")
			}
			for _, secret := range []string{"app-user", "pw-not-real", "ledger", "127.0.0.1"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("%q is in %q", secret, err)
				}
			}
		})
	}
}

func TestRedactPassword_Given_a_sqlite_server_When_an_error_quotes_it_Then_only_the_password_is_hidden(t *testing.T) {
	tests := []struct{ name, server, want string }{
		{"plain path", "/data/shop.db", "cannot open /data/shop.db"},
		{"relative path", "shop.db", "cannot open shop.db"},
		{"password option", "/data/shop.db?password=pw-not-real", "cannot open /data/shop.db?password=***"},
		{"key option", "/data/shop.db?mode=ro&_key=pw-not-real", "cannot open /data/shop.db?mode=ro&_key=***"},
		{"url password", "sqlite://app-user:pw-not-real@host/shop.db", "cannot open sqlite://app-user:***@host/shop.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cause := errors.New("cannot open " + tt.server)

			got := redactPassword(cause, tt.server)

			if got.Error() != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			if !errors.Is(got, cause) {
				t.Fatal("the cause is hidden from errors.Is")
			}
		})
	}
}
