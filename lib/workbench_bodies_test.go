// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

func TestAskBodies_Given_more_rows_than_the_limit_Then_it_says_it_cut_them(t *testing.T) {
	var items []string
	for i := 1; i <= 50; i++ {
		items = append(items, fmt.Sprintf(`{"name":"n%d","total":%d}`, i, i))
	}
	body := `{"items":[` + strings.Join(items, ",") + `]}`

	got, err := AskBodies(context.Background(), []WorkbenchBody{{Name: "orders", Body: body}}, WorkbenchSQL, "SELECT * FROM orders", 10)

	if err != nil || len(got.Rows) != 10 || !got.Truncated {
		t.Fatalf("rows %d truncated %v err %v", len(got.Rows), got.Truncated, err)
	}
}

func TestAskBodies_Given_two_responses_and_a_label_and_a_number_Then_they_are_joined_and_a_chart_is_offered(t *testing.T) {
	users := `{"data":[{"id":1,"name":"ada"},{"id":2,"name":"bob"}]}`
	orders := `[{"user_id":1,"total":30},{"user_id":2,"total":12},{"user_id":1,"total":5}]`

	got, err := AskBodies(context.Background(), []WorkbenchBody{{Name: "users", Body: users}, {Name: "orders", Body: orders}}, WorkbenchSQL,
		"SELECT users.name AS name, sum(orders.total) AS total FROM users JOIN orders ON orders.user_id = users.id GROUP BY users.name ORDER BY name", 0)

	if err != nil || len(got.Rows) != 2 || len(got.Tables) != 2 {
		t.Fatalf("rows %v tables %v err %v", got.Rows, got.Tables, err)
	}
	if got.Chart == nil || got.Chart.LabelColumn != "name" || got.Chart.ValueColumn != "total" || len(got.Chart.Values) != 2 || got.Chart.Values[0] != 35 {
		t.Errorf("chart %+v", got.Chart)
	}
}

func TestAskBodies_Given_a_body_that_is_not_JSON_or_a_statement_that_writes_Then_it_is_an_error_and_nothing_else_is_returned(t *testing.T) {
	tests := []struct{ name, body, statement string }{
		{"not json", "<html>nope</html>", "SELECT * FROM r"},
		{"insert", `[{"a":1}]`, "INSERT INTO r VALUES (2)"},
		{"attach a file", `[{"a":1}]`, "ATTACH DATABASE 'x.db' AS x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AskBodies(context.Background(), []WorkbenchBody{{Name: "r", Body: tt.body}}, WorkbenchSQL, tt.statement, 0)

			if err == nil || len(got.Rows) != 0 {
				t.Errorf("rows %v err %v", got.Rows, err)
			}
		})
	}
}

func TestAskBodies_Given_the_caller_has_stopped_Then_it_does_not_answer(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	stop()

	got, err := AskBodies(ctx, []WorkbenchBody{{Name: "r", Body: `[{"a":1}]`}}, WorkbenchSQL, "SELECT * FROM r", 0)

	if err == nil && len(got.Rows) != 0 {
		t.Errorf("a stopped question was answered: %+v", got)
	}
}

func TestMessagesOf_Given_a_record_of_several_received_messages_Then_each_is_a_row(t *testing.T) {
	// Before: only the first message of a receive could be asked about.
	msg := func(direction, text string) engine.RecordMessage {
		return engine.RecordMessage{Direction: direction, Body: engine.Body{Text: text}}
	}
	rec := engine.Record{Kind: engine.KindAsync, Messages: []engine.RecordMessage{msg("sent", `{"n":0}`), msg("received", `{"n":1}`), msg("received", `{"n":2}`), msg("received", "plain")}}

	list, ok := messagesOf(rec)
	tables, err := DescribeBodies([]WorkbenchBody{{Name: "queue", Body: list}})

	if !ok || err != nil || tables[0].Rows != 3 {
		t.Fatalf("list %q ok %v tables %+v err %v", list, ok, tables, err)
	}
	if _, ok := messagesOf(engine.Record{Messages: rec.Messages[:2]}); ok {
		t.Error("one received message is read as it is, for the list it may hold")
	}
}
