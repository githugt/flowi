// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/model"
)

// isEventStream says whether an operation answers with text/event-stream and nothing JSON: a stream to listen to, not
// a response to read (OpenAPI 3.2 describes each event with itemSchema).
func isEventStream(op map[string]any, res *resolver) bool {
	responses, _ := op["responses"].(map[string]any)
	for code, r := range responses {
		if !strings.HasPrefix(code, "2") {
			continue
		}
		rm, _ := res.resolve(r).(map[string]any)
		content, _ := rm["content"].(map[string]any)
		_, stream := content["text/event-stream"]
		if stream && jsonSchemaOf(rm) == nil {
			return true
		}
	}
	return false
}

// canListen says whether an SSE request can stand for the operation: it is sent as a GET, without a body. Any other
// streaming operation stays an HTTP request, which keeps its method and body.
func canListen(op operation) bool {
	_, hasBody := op.op["requestBody"]
	return op.method == "get" && !hasBody
}

// serverSentEvents turns v into a message request that listens to the stream at v's address.
func serverSentEvents(v model.RequestVersion) model.RequestVersion {
	return model.RequestVersion{
		Label: v.Label, Docs: v.Docs, Headers: v.Headers,
		Async: &model.Async{Protocol: model.ProtocolSSE, Server: streamAddress(v), Receive: &model.AsyncReceive{Count: 1, Timeout: 30 * time.Second}},
	}
}

// streamAddress is v's address with its query parameters written into it, as a message request has no query of its
// own. A required parameter is written as name={{value}}; an optional one is an expression that adds &name=value only
// when there is a value, as an HTTP request leaves it out. Values go in as they are: templates cannot URL-encode.
func streamAddress(v model.RequestVersion) string {
	if len(v.Query) == 0 {
		return v.URL
	}
	var required []string
	var optional strings.Builder
	for _, kv := range v.Query {
		name, key := url.QueryEscape(kv.Key)+"=", ParamKey(kv.Key)
		if kv.Value == "{{"+key+"}}" {
			required = append(required, name+kv.Value)
			continue
		}
		fmt.Fprintf(&optional, "{{(%[1]s ?? '') == '' ? '' : '&%[2]s' + string(%[1]s ?? '')}}", key, name)
	}
	separator := "?"
	if strings.Contains(v.URL, "?") {
		separator = "&"
	}
	return v.URL + separator + strings.Join(required, "&") + optional.String()
}
