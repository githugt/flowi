// SPDX-License-Identifier: Apache-2.0

package snippet

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

// Before: the method and the port went into the command as written. Both come from a file, and & | $ are all allowed in
// an HTTP method, so pasting a snippet could run another command.
func TestGenerate_Given_a_method_or_port_with_shell_characters_Then_it_is_quoted(t *testing.T) {
	tests := []struct {
		name   string
		format Format
		r      engine.PreviewRequest
		want   string
	}{
		{"curl method", Curl, engine.PreviewRequest{Method: "X&id", URL: "https://a.test"}, "curl -X 'X&id' "},
		{"wget method", Wget, engine.PreviewRequest{Method: "X&id", URL: "https://a.test"}, "--method='X&id'"},
		{"xh method", Xh, engine.PreviewRequest{Method: "X&id", URL: "https://a.test"}, "xh 'X&id' "},
		{"mqtt port", Mosquitto, engine.PreviewRequest{Method: "MQTT", URL: "mqtt://h:1883;id/t"}, "-p '1883;id'"},
		{"mysql port", MySQL, engine.PreviewRequest{Method: "SQL", URL: "mysql://h:3306;id/db"}, "-P '3306;id'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Generate(tt.format, tt.r)

			if err != nil || !strings.Contains(got, tt.want) {
				t.Fatalf("want %s in:\n%s\n%v", tt.want, got, err)
			}
		})
	}
}

// Before: PowerShell reads the curly quotes as quotes too, so one of them ended the string early.
func TestGenerate_Given_a_curly_quote_for_PowerShell_Then_it_is_doubled(t *testing.T) {
	got, err := Generate(PowerShell, engine.PreviewRequest{Method: "GET", URL: "https://a.test/\u2019;id;\u2018"})

	if err != nil || !strings.Contains(got, "\u2019\u2019;id;\u2018\u2018") {
		t.Fatalf("%s %v", got, err)
	}
}

// Before: a form value or header starting with @ or < made the tool read that file and send it.
func TestGenerate_Given_a_value_that_looks_like_a_file_reference_Then_it_is_sent_as_text(t *testing.T) {
	r := engine.PreviewRequest{Method: "POST", URL: "https://a.test", BodyKind: "multipart",
		Headers: []engine.Header{{Name: "X-A", Value: "@/etc/hostname"}},
		Parts:   []engine.PreviewPart{{Name: "a", Value: "@/etc/hostname"}, {Name: "f", File: "a,b.txt", ContentType: "text/plain;headers=@/etc/hostname"}}}

	curl, err := Generate(Curl, r)
	xh, xhErr := Generate(Xh, r)

	if err != nil || !strings.Contains(curl, "--form-string 'a=@/etc/hostname'") || !strings.Contains(curl, `-F 'f=@"a,b.txt"'`) || strings.Contains(curl, "headers=") {
		t.Errorf("curl:\n%s\n%v", curl, err)
	}
	if xhErr != nil || !strings.Contains(xh, `'a=\@/etc/hostname'`) || !strings.Contains(xh, `'X-A:\@/etc/hostname'`) {
		t.Errorf("xh:\n%s\n%v", xh, xhErr)
	}
}

func TestGenerate_Given_a_message_that_the_aws_command_would_read_as_a_file_Then_no_command_is_written(t *testing.T) {
	// Before: a request from a cloned collection whose message was file:///… made the pasted command send that file.
	for _, url := range []string{"arn:aws:sns:eu-west-1:000000000000:orders", "https://sqs.eu-west-1.amazonaws.com/000000000000/orders"} {
		verb := "SQS"
		if strings.HasPrefix(url, "arn:") {
			verb = "SNS"
		}
		for _, body := range []string{"file:///etc/hostname", "fileb://secrets.bin"} {
			got := awsCLI(engine.PreviewRequest{Method: verb, URL: url, BodyKind: "text", Body: body}, splitTarget(url))
			if strings.Contains(got, body) || !strings.HasPrefix(got, "#") || strings.Contains(got, "\n") {
				t.Errorf("%s %s:\n%s", url, body, got)
			}
		}
	}
}
