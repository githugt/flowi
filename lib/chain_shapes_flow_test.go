// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// The app's chain builder writes flows of these shapes: asking page after page, asking until something is ready, and
// reading an id from a Location header. The nodes below are the ones it writes (app/internal/bridge/collection_chain_shapes.go
// and collection_chain.go); this runs them against a server, so what the builder offers is known to run, not only to read well.

func shapeSet(id, name, expr string) model.Node {
	return model.Node{ID: id, Type: "set", Values: []model.SetValue{{Name: name, Value: "{{" + expr + "}}"}}}
}

func shapeCall(t *testing.T, w *Workspace, id, path string, with ...model.KeyValue) model.Node {
	t.Helper()
	for _, c := range w.Collections().List() {
		for _, r := range c.Requests {
			if r.Path == path {
				return model.Node{ID: id, Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: r.ID, Path: r.Path}, With: with}}
			}
		}
	}
	t.Fatalf("no request %s", path)
	return model.Node{}
}

type shapeServer struct {
	mu    sync.Mutex
	calls []string
	polls int
}

func (s *shapeServer) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, r.URL.RequestURI())
	rw.Header().Set("Content-Type", "application/json")
	q := r.URL.Query()
	switch r.URL.Path {
	case "/numbered": // three pages, then a flag that says there is no more
		n, _ := strconv.Atoi(q.Get("page"))
		_, _ = rw.Write([]byte(`{"items":[{"id":` + strconv.Itoa(n) + `}],"has_more":` + strconv.FormatBool(n < 3) + `}`))
	case "/cursored": // c1 → c2 → c3 → null
		next := map[string]string{"": `"c2"`, "c2": `"c3"`, "c3": `null`}[q.Get("cursor")]
		_, _ = rw.Write([]byte(`{"items":[{"id":"` + q.Get("cursor") + `"}],"next":` + next + `}`))
	case "/offset": // two rows a page, five in all, then an empty page
		n, _ := strconv.Atoi(q.Get("offset"))
		rows := []string{}
		for i := n; i < min(n+2, 5); i++ {
			rows = append(rows, `{"id":`+strconv.Itoa(i)+`}`)
		}
		_, _ = rw.Write([]byte(`{"items":[` + strings.Join(rows, ",") + `]}`))
	case "/job":
		s.polls++
		status := "pending"
		if s.polls >= 3 {
			status = "done"
		}
		_, _ = rw.Write([]byte(`{"status":"` + status + `"}`))
	case "/make":
		rw.Header().Set("Location", "http://"+r.Host+"/things/t_77")
		rw.WriteHeader(http.StatusCreated)
	default:
		_, _ = rw.Write([]byte(`{"path":"` + r.URL.Path + `"}`))
	}
}

func runShape(t *testing.T, w *Workspace, nodes ...model.Node) engine.RunResult {
	t.Helper()
	collection := w.Collections().List()[0].Manifest.ID
	draft := model.Flow{Meta: model.Meta{Name: "shape"}, Nodes: nodes}
	if p, err := w.Flows().PreviewNew(collection, "shape", draft); err != nil || len(p.Problems) > 0 {
		t.Fatalf("the flow does not validate: %v %v", err, p.Problems)
	}
	run, err := w.Flows().Try(context.Background(), collection, draft, RunOptions{Env: "local"})
	if err != nil {
		t.Fatal(err)
	}
	return drainTry(run)
}

func shapeWorkspace(t *testing.T) (*Workspace, *shapeServer) {
	t.Helper()
	srv := &shapeServer{}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	w := demoWorkspace(t)
	for path, url := range map[string]string{
		"shape/numbered": "/numbered?page={{page}}", "shape/cursored": "/cursored?cursor={{cursor}}", "shape/offset": "/offset?offset={{offset}}",
		"shape/job": "/job", "shape/make": "/make", "shape/thing": "/things/{{thing_id}}",
	} {
		method := "GET"
		if path == "shape/make" {
			method = "POST"
		}
		templateRequest(t, w, path, model.RequestVersion{Method: method, URL: ts.URL + url})
	}
	return w, srv
}

func TestChainShapes_Given_pages_that_end_with_a_flag_When_walked_Then_every_page_is_asked_once_and_no_more(t *testing.T) {
	// Before: a list that comes in pages was read as one page, with a flow input called page nobody could fill meaningfully.
	// Arrange
	w, srv := shapeWorkspace(t)
	call := shapeCall(t, w, "numbered", "shape/numbered", model.KeyValue{Key: "page", Value: "{{vars.page}}"})
	loop := model.Node{ID: "each_page", Type: "run_till", Params: []model.Field{{Key: "until", Value: "nodes.numbered.body.has_more == false"}, {Key: "max", Value: int64(20)}},
		Body: []model.Node{call, shapeSet("next_page", "page", "vars.page + 1")}}

	// Act
	res := runShape(t, w, shapeSet("first_page", "page", "1"), loop)

	// Assert
	if res.Status != engine.StatusPassed || !slices.Equal(srv.calls, []string{"/numbered?page=1", "/numbered?page=2", "/numbered?page=3"}) {
		t.Fatalf("status %v diags %v calls %v", res.Status, res.Diags, srv.calls)
	}
}

func TestChainShapes_Given_a_cursor_When_walked_Then_each_answer_gives_the_next_cursor_until_it_is_empty(t *testing.T) {
	// Arrange
	w, srv := shapeWorkspace(t)
	call := shapeCall(t, w, "cursored", "shape/cursored", model.KeyValue{Key: "cursor", Value: "{{vars.cursor}}"})
	loop := model.Node{ID: "each_page", Type: "run_till", Params: []model.Field{{Key: "until", Value: "nodes.cursored.body.next == empty"}, {Key: "max", Value: int64(20)}},
		Body: []model.Node{call, shapeSet("next_page", "cursor", "nodes.cursored.body.next")}}

	// Act
	res := runShape(t, w, shapeSet("first_page", "cursor", `""`), loop)

	// Assert
	if res.Status != engine.StatusPassed || !slices.Equal(srv.calls, []string{"/cursored?cursor=", "/cursored?cursor=c2", "/cursored?cursor=c3"}) {
		t.Fatalf("status %v diags %v calls %v", res.Status, res.Diags, srv.calls)
	}
}

func TestChainShapes_Given_an_offset_and_no_flag_When_walked_Then_it_moves_on_by_the_rows_it_got_and_stops_on_an_empty_page(t *testing.T) {
	// Arrange
	w, srv := shapeWorkspace(t)
	call := shapeCall(t, w, "offset", "shape/offset", model.KeyValue{Key: "offset", Value: "{{vars.offset}}"})
	loop := model.Node{ID: "each_page", Type: "run_till", Params: []model.Field{{Key: "until", Value: "len(nodes.offset.body.items) == 0"}, {Key: "max", Value: int64(20)}},
		Body: []model.Node{call, shapeSet("next_page", "offset", "vars.offset + len(nodes.offset.body.items)")}}

	// Act
	res := runShape(t, w, shapeSet("first_page", "offset", "0"), loop)

	// Assert
	if res.Status != engine.StatusPassed || !slices.Equal(srv.calls, []string{"/offset?offset=0", "/offset?offset=2", "/offset?offset=4", "/offset?offset=5"}) {
		t.Fatalf("status %v diags %v calls %v", res.Status, res.Diags, srv.calls)
	}
}

func TestChainShapes_Given_a_read_that_says_pending_When_asked_until_ready_Then_it_is_asked_again_until_the_status_is_done(t *testing.T) {
	// Arrange
	w, srv := shapeWorkspace(t)
	wait := model.Node{ID: "wait_until_ready", Type: "run_till", Params: []model.Field{{Key: "until", Value: `nodes.job.body.status == "done"`}, {Key: "max", Value: int64(10)}, {Key: "interval", Value: "1ms"}},
		Body: []model.Node{shapeCall(t, w, "job", "shape/job")}}

	// Act
	res := runShape(t, w, wait)

	// Assert
	if res.Status != engine.StatusPassed || len(srv.calls) != 3 {
		t.Fatalf("status %v diags %v calls %v", res.Status, res.Diags, srv.calls)
	}
}

func TestChainShapes_Given_a_create_that_answers_with_a_Location_header_When_read_Then_the_next_step_takes_the_id_from_its_end(t *testing.T) {
	// Before: an id that only the Location header held could not be passed on.
	// Arrange
	w, srv := shapeWorkspace(t)
	create := shapeCall(t, w, "make", "shape/make")
	read := shapeCall(t, w, "thing", "shape/thing", model.KeyValue{Key: "thing_id", Value: `{{last(split(nodes.make.headers.Location, "/"))}}`})

	// Act
	res := runShape(t, w, create, read)

	// Assert
	if res.Status != engine.StatusPassed || !slices.Equal(srv.calls, []string{"/make", "/things/t_77"}) {
		t.Fatalf("status %v diags %v calls %v", res.Status, res.Diags, srv.calls)
	}
}
