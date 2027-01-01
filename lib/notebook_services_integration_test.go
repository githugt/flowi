// SPDX-License-Identifier: Apache-2.0

//go:build integration

// The example's `services` notebook against the containers of testdata/compose/docker-compose.yml (just
// test-integration). It does here what the page tells a person to run by hand: load data/shop.sql into PostgreSQL and
// make the topic, the queue and the subscription in LocalStack.

package flowi

import (
	"database/sql"
	"io/fs"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	_ "github.com/jackc/pgx/v5/stdlib" // the "pgx" driver

	"github.com/githugt/flowi/lib/examples"
)

// untilReady calls do until it works, while a container that was just started gets ready.
func untilReady(t *testing.T, what string, do func() error) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for {
		err := do()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: %v (are the containers up?)", what, err)
		}
		time.Sleep(time.Second) // polling a real server: there is nothing to wait on
	}
}

func loadShop(t *testing.T) {
	t.Helper()
	script, err := fs.ReadFile(examples.UserCreation(), "data/shop.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", "postgres://flowi:flowi@127.0.0.1:5433/flowi?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close() //nolint:errcheck // a test's own handle
	untilReady(t, "loading data/shop.sql into PostgreSQL", func() error {
		_, err := db.ExecContext(t.Context(), string(script))
		return err
	})
}

func makeQueueAndTopic(t *testing.T) {
	t.Helper()
	cfg, err := config.LoadDefaultConfig(t.Context(), config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")))
	if err != nil {
		t.Fatal(err)
	}
	endpoint := aws.String("http://127.0.0.1:4566")
	queues := sqs.NewFromConfig(cfg, func(o *sqs.Options) { o.BaseEndpoint = endpoint })
	topics := sns.NewFromConfig(cfg, func(o *sns.Options) { o.BaseEndpoint = endpoint })
	untilReady(t, "creating the queue in LocalStack", func() error {
		_, err := queues.CreateQueue(t.Context(), &sqs.CreateQueueInput{QueueName: aws.String("flowi-demo")})
		return err
	})
	topic, err := topics.CreateTopic(t.Context(), &sns.CreateTopicInput{Name: aws.String("flowi-demo")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := topics.Subscribe(t.Context(), &sns.SubscribeInput{
		TopicArn: topic.TopicArn, Protocol: aws.String("sqs"), Endpoint: aws.String("arn:aws:sqs:us-east-1:000000000000:flowi-demo"),
		Attributes: map[string]string{"RawMessageDelivery": "true"}}); err != nil {
		t.Fatal(err)
	}
}

func TestServicesNotebook_Given_its_containers_are_up_When_it_is_run_Then_every_block_passes(t *testing.T) {
	// Arrange
	loadShop(t)
	makeQueueAndTopic(t)
	w, _ := tokenWorkspace(t)
	t.Cleanup(w.Examples().Close)
	ex, err := w.Examples().Open()
	if err != nil {
		t.Fatal(err)
	}

	// Act
	run, err := w.Notebooks().Run(t.Context(), ex.Collection, "services", NotebookRunOptions{Env: ex.Env})

	// Assert
	if err != nil || run.Passed != 6 || run.Failed != 0 {
		t.Fatalf("passed %d failed %d err %v results %+v", run.Passed, run.Failed, err, run.Results)
	}
}
