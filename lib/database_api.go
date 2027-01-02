// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/internal/sendscope"
	"github.com/githugt/flowi/lib/model"
)

// A database browser asks a database about itself through the send path of a request, so that the address is read
// with the environment's variables and secrets, the rules on where a secret may go apply, and nothing can write.

const (
	catalogRows  = 50_000 // columns of a large database; more is said to be cut
	countedLimit = 200    // SQLite tables whose rows are counted
	// HiddenValue stands in a sample row for the value of a column named like a secret.
	HiddenValue = "(hidden)"
)

// DatabaseSource is a database the open collections know: the one a database request queries, or a connection with a
// database address.
type DatabaseSource struct {
	ID         string // stays the same while the request or the connection does
	Collection model.ID
	Request    model.ID // "" for a connection
	Name       string
	Driver     string
	server     string // the address as written, a template
}

// Database is what a source holds.
type Database struct {
	Tables    []dataset.CatalogTable
	Truncated bool // there are more columns than were read
}

// DatabaseSources lists the databases of the open collections, each once.
func (fa Sending) DatabaseSources() []DatabaseSource {
	w := fa.w
	var out []DatabaseSource
	seen := map[string]bool{}
	add := func(s DatabaseSource) {
		key := s.Driver + "\x00" + s.server
		if s.server != "" && !seen[key] {
			seen[key] = true
			out = append(out, s)
		}
	}
	collections := w.Collections().List()
	for _, c := range collections {
		for _, r := range c.Requests {
			for _, v := range r.Versions {
				if d := v.Dataset; d != nil {
					add(DatabaseSource{ID: string(c.Manifest.ID) + "/" + string(r.ID), Collection: c.Manifest.ID, Request: r.ID, Name: databaseName(d.Server, r.Name), Driver: d.Driver, server: d.Server})
				}
			}
		}
	}
	for _, c := range collections {
		for _, conn := range append(slices.Clone(c.Manifest.Connections), w.Settings().WorkspaceConnections()...) {
			if driver := driverOf(conn.URL); driver != "" {
				add(DatabaseSource{ID: string(c.Manifest.ID) + "/connection/" + conn.Name, Collection: c.Manifest.ID, Name: conn.Name, Driver: driver, server: conn.URL})
			}
		}
	}
	return out
}

// driverOf is the database a connection's address names, "" for an address of something else.
func driverOf(address string) string {
	scheme, _, found := strings.Cut(address, "://")
	if !found {
		return ""
	}
	switch strings.ToLower(scheme) {
	case "postgres", "postgresql":
		return model.DriverPostgres
	case "mysql":
		return model.DriverMySQL
	case "mariadb":
		return model.DriverMariaDB
	}
	return ""
}

// databaseName is what a person calls the database at server: the database of an address, the file of SQLite, the
// template itself when the whole address is a variable, else fallback.
func databaseName(server, fallback string) string {
	if strings.HasPrefix(strings.TrimSpace(server), "{{") {
		return server
	}
	if u, err := url.Parse(server); err == nil && u.Scheme != "" && u.Host != "" {
		if name := strings.Trim(u.Path, "/"); name != "" {
			return name
		}
		return u.Hostname()
	}
	if name := path.Base(filepath.ToSlash(server)); name != "." && name != "/" {
		return name
	}
	return fallback
}

// Database reads the tables, columns and keys of a source in an environment.
func (fa Sending) Database(ctx context.Context, sourceID, env string) (Database, error) {
	src, err := fa.databaseSource(sourceID)
	if err != nil {
		return Database{}, err
	}
	statements, err := dataset.Catalog(src.Driver)
	if err != nil {
		return Database{}, err
	}
	tables, _, err := fa.readRows(ctx, src, env, statements.Tables)
	if err != nil {
		return Database{}, err
	}
	columns, cutShort, err := fa.readRows(ctx, src, env, statements.Columns)
	if err != nil {
		return Database{}, err
	}
	keys, _, err := fa.readRows(ctx, src, env, statements.Keys)
	if err != nil {
		return Database{}, err
	}
	out := Database{Tables: dataset.AssembleCatalog(tables, columns, keys), Truncated: cutShort}
	if src.Driver == model.DriverSQLite {
		fa.countRows(ctx, src, env, out.Tables)
	}
	return out, nil
}

// countRows fills in the row counts of a SQLite database, which keeps no estimate. A count that fails leaves them
// unknown.
func (fa Sending) countRows(ctx context.Context, src DatabaseSource, env string, tables []dataset.CatalogTable) {
	var names []string
	var at []int
	for i, t := range tables {
		if !t.View && len(names) < countedLimit {
			names, at = append(names, t.Name), append(at, i)
		}
	}
	if len(names) == 0 {
		return
	}
	rows, _, err := fa.readRows(ctx, src, env, dataset.CountStatement(src.Driver, names))
	if err != nil {
		return
	}
	for _, r := range rows {
		var n int
		var count int64
		if _, err := fmt.Sscan(fmt.Sprint(r["table_number"]), &n); err != nil || n < 0 || n >= len(at) {
			continue
		}
		if _, err := fmt.Sscan(fmt.Sprint(r["row_count"]), &count); err == nil {
			tables[at[n]].Rows = count
		}
	}
}

// DatabaseSample reads the first rows of a table. The values of a column named like a secret are not given.
func (fa Sending) DatabaseSample(ctx context.Context, sourceID, env, schema, table string, columns []string, limit int) ([][]string, error) {
	src, err := fa.databaseSource(sourceID)
	if err != nil {
		return nil, err
	}
	statement := fmt.Sprintf("SELECT * FROM %s LIMIT %d", dataset.QuoteName(src.Driver, schema, table), limit)
	rows, _, err := fa.readRows(ctx, src, env, statement)
	if err != nil {
		return nil, err
	}
	out := make([][]string, len(rows))
	for i, r := range rows {
		out[i] = make([]string, len(columns))
		for j, name := range columns {
			switch v := r[name]; {
			case v == nil:
				out[i][j] = "NULL"
			case credname.Sensitive(name):
				out[i][j] = HiddenValue
			default:
				out[i][j] = fmt.Sprint(v)
			}
		}
	}
	return out, nil
}

// NewDatabaseQuery makes a database request that queries a source, named after a table, for the person to go on
// with. It goes into the source's own collection: its address may be a file beside it, or use its variables.
func (fa Sending) NewDatabaseQuery(sourceID, table, statement string) (RequestTarget, error) {
	src, err := fa.databaseSource(sourceID)
	if err != nil {
		return RequestTarget{}, err
	}
	w := fa.w
	path, err := w.freeRequestPath(src.Collection, safeFileName(table)+"-query")
	if err != nil {
		return RequestTarget{}, err
	}
	t, err := w.Requests().New(src.Collection, path)
	if err != nil {
		return RequestTarget{}, err
	}
	_, r, err := w.requestFor(t)
	if err != nil {
		return RequestTarget{}, err
	}
	r.Versions = []model.RequestVersion{{Label: r.Versions[0].Label, Dataset: &model.Dataset{Driver: src.Driver, Server: src.server, Query: statement}}}
	if err := w.Requests().Save(t, r, SaveOptions{DropComments: true}); err != nil {
		return RequestTarget{}, err
	}
	return t, nil
}

// safeFileName is name as the name of a request file: letters, digits, _ and - are kept.
func safeFileName(name string) string {
	out := strings.Map(func(r rune) rune {
		if r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, name)
	if strings.Trim(out, "-_") == "" {
		return "table"
	}
	return out
}

// freeRequestPath is path, or path-2, path-3 …, whichever no request of the collection has yet.
func (w *Workspace) freeRequestPath(collection model.ID, path string) (string, error) {
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return "", diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	for n := 1; n <= untitledLimit; n++ {
		p := path
		if n > 1 {
			p = fmt.Sprintf("%s-%d", path, n)
		}
		if _, err := os.Stat(filepath.Join(c.Root, "requests", p+".req.yaml")); errors.Is(err, fs.ErrNotExist) {
			return p, nil
		}
	}
	return "", fmt.Errorf("no free request name like %s in %s", path, c.Manifest.Name)
}

func (fa Sending) databaseSource(id string) (DatabaseSource, error) {
	for _, s := range fa.DatabaseSources() {
		if s.ID == id {
			return s, nil
		}
	}
	return DatabaseSource{}, errors.New("that database is no longer in the open collections")
}

// readRows runs one read-only statement on a source as a request would be sent, with no hooks, nothing saved and
// nothing learned from it.
func (fa Sending) readRows(ctx context.Context, src DatabaseSource, env, statement string) ([]map[string]any, bool, error) {
	w := fa.w
	w.mu.RLock()
	c, ok := w.collection(src.Collection)
	w.mu.RUnlock()
	if !ok {
		return nil, false, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(src.Collection)})
	}
	r := model.Request{Meta: model.Meta{ID: w.newID(), Name: "Database browser"}, Path: "database-browser", File: filepath.Join(c.Root, "requests", "database-browser.req.yaml")}
	if i := slices.IndexFunc(c.Requests, func(x model.Request) bool { return x.ID == src.Request }); i >= 0 {
		r = c.Requests[i] // its folder's settings (a timeout, TLS) apply
	}
	r.Default, r.Versions = "1", []model.RequestVersion{{Label: "1", Dataset: &model.Dataset{Driver: src.Driver, Server: src.server, Query: statement, Limit: catalogRows}}}
	if err := w.sendable(c, env, sendscope.OfSend(w.Collections().List(), c, r)); err != nil {
		return nil, false, err
	}
	if err := w.unlockFor(c, env); err != nil {
		return nil, false, err
	}
	in, err := sendInput(c, r, SendOptions{Env: env, Save: "none", Hooks: model.HookControl{Mode: "none"}})
	if err != nil {
		return nil, false, err
	}
	ro := w.asReplay(src.Collection, RunOptions{Env: env})
	deps := w.confine(w.engineDeps(), ro, w.runEnviron(c, ro))
	deps.Schemas, deps.OnSend = nil, nil
	send := engine.StartSend(ctx, deps, in)
	for range send.Events() {
	}
	return queryRows(send.Wait())
}

// queryRows is the rows of a finished query, or why there are none, in words.
func queryRows(res engine.SendResult) ([]map[string]any, bool, error) {
	for _, d := range res.Diags {
		if d.Severity == diag.SeverityError {
			return nil, false, errors.New(diag.Text(d))
		}
	}
	var body map[string]any
	if res.Record != nil {
		body, _ = res.Record.Body.Parsed().(map[string]any)
	}
	if body == nil {
		if res.Record != nil && len(res.Record.Attempts) > 0 && res.Record.Attempts[0].Error != "" {
			return nil, false, errors.New(res.Record.Attempts[0].Error)
		}
		return nil, false, errors.New("the database did not answer")
	}
	list, _ := body["rows"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if row, ok := item.(map[string]any); ok {
			out = append(out, row)
		}
	}
	cutShort, _ := body["truncated"].(bool)
	return out, cutShort, nil
}
