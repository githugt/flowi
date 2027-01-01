// SPDX-License-Identifier: Apache-2.0

package snippet

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Format is a snippet language.
type Format string

// Formats.
const (
	Curl       Format = "curl"
	Wget       Format = "wget"
	PowerShell Format = "powershell"
	Xh         Format = "xh"
	HTTPFile   Format = "http"
	Fetch      Format = "fetch"
	Python     Format = "python"
)

// Formats lists every format, in display order.
func Formats() []Format { return []Format{Curl, Wget, PowerShell, Xh, HTTPFile, Fetch, Python} }

// Label is a format's display name.
func Label(f Format) string {
	switch f {
	case Curl:
		return "cURL"
	case Wget:
		return "Shell – wget"
	case PowerShell:
		return "PowerShell – Invoke-RestMethod"
	case Xh:
		return "xh / HTTPie"
	case HTTPFile:
		return ".http file"
	case Fetch:
		return "JavaScript – fetch"
	case Python:
		return "Python – requests"
	}
	if l, ok := otherLabels()[f]; ok {
		return l
	}
	if l, ok := moreLabels()[f]; ok {
		return l
	}
	return string(f)
}

// Generate renders r as format f.
func Generate(f Format, r engine.PreviewRequest) (string, error) {
	if text, ok, err := generateOther(f, r); ok {
		return text, err
	}
	if r.Method == model.GraphQLSubscriptionVerb {
		return "", fmt.Errorf("%s cannot say this request: it is a GraphQL subscription, a WebSocket stream (websocat can)", Label(f))
	}
	switch f {
	case Curl:
		if text, ok := curlForKind(r); ok {
			return text, nil
		}
		return curl(r), nil
	case Wget:
		return wget(r), nil
	case PowerShell:
		return powerShell(r), nil
	case Xh:
		return xh(r), nil
	case HTTPFile:
		return httpFile(r), nil
	case Fetch:
		return fetchJS(r), nil
	case Python:
		return pythonRequests(r), nil
	}
	return "", fmt.Errorf("unknown snippet format %q", f)
}

// shellQuote single-quotes s for a POSIX shell.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// psQuote single-quotes s for PowerShell, which reads the curly single quotes as quotes too.
func psQuote(s string) string {
	doubled := strings.NewReplacer("'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019", "\u201a", "\u201a\u201a", "\u201b", "\u201b\u201b")
	return "'" + doubled.Replace(s) + "'"
}

// plainWord is what a shell reads as one word, as written. A method or a port comes from a file, and may hold anything.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// shellWord is s as it stands when the shell reads it as written, else quoted.
func shellWord(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return shellQuote(s)
}

const (
	shellContinuation = " \\\n  "
	psContinuation    = " `\n  "
)

func curl(r engine.PreviewRequest) string {
	args := []string{"curl"}
	switch r.Method {
	case "", http.MethodGet:
	case http.MethodHead:
		args[0] = "curl -I"
	default:
		args[0] = "curl -X " + shellWord(r.Method)
	}
	args[0] += " " + shellQuote(r.URL)
	for _, h := range r.Headers {
		args = append(args, "-H "+shellQuote(h.Name+": "+h.Value))
	}
	switch r.BodyKind {
	case "text", "form":
		args = append(args, "--data-raw "+shellQuote(r.Body))
	case "file":
		args = append(args, "--data-binary "+shellQuote("@"+r.File))
	case "multipart":
		for _, p := range r.Parts {
			// --form-string sends the value as written; -F reads a file for a value that starts with @ or <.
			flag := "--form-string "
			if p.File != "" {
				flag = "-F "
			}
			args = append(args, flag+shellQuote(curlPart(p)))
		}
	}
	return strings.Join(args, shellContinuation)
}

func curlPart(p engine.PreviewPart) string {
	if p.File == "" {
		return p.Name + "=" + p.Value
	}
	file := p.File
	if strings.ContainsAny(file, `,;"`) { // curl takes these to end the name, or to begin another
		file = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(file) + `"`
	}
	out := p.Name + "=@" + file
	if p.ContentType != "" && !curlOptions.MatchString(p.ContentType) {
		out += ";type=" + p.ContentType
	}
	return out
}

// curlOptions is what -F reads after a content type as an option of its own; headers=@file reads a file.
var curlOptions = regexp.MustCompile(`;\s*(headers|filename|encoder)\s*=`)

func wget(r engine.PreviewRequest) string {
	if r.BodyKind == "multipart" {
		return "# wget cannot send multipart/form-data; use the cURL or xh snippet instead."
	}
	args := []string{"wget -O -"}
	if r.Method != "" && r.Method != http.MethodGet {
		args[0] += " --method=" + shellWord(r.Method)
	}
	for _, h := range r.Headers {
		args = append(args, "--header="+shellQuote(h.Name+": "+h.Value))
	}
	switch r.BodyKind {
	case "text", "form":
		args = append(args, "--body-data="+shellQuote(r.Body))
	case "file":
		args = append(args, "--body-file="+shellQuote(r.File))
	}
	args = append(args, shellQuote(r.URL))
	return strings.Join(args, shellContinuation)
}

// psMethod is the method parameter: -Method takes only the methods PowerShell knows by name; any other (QUERY, PROPFIND, …)
// goes in -CustomMethod, which sends the name as written.
func psMethod(method string) string {
	switch strings.ToUpper(method) {
	case "", "GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS", "TRACE":
		if method == "" {
			return "-Method Get"
		}
		return "-Method " + strings.ToUpper(method[:1]) + strings.ToLower(method[1:])
	}
	return "-CustomMethod " + psQuote(method)
}

func powerShell(r engine.PreviewRequest) string {
	args := []string{"Invoke-RestMethod " + psMethod(r.Method) + " -Uri " + psQuote(r.URL)}
	var others []string
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, "Content-Type") {
			args = append(args, "-ContentType "+psQuote(h.Value))
			continue
		}
		others = append(others, psQuote(h.Name)+" = "+psQuote(h.Value))
	}
	if len(others) > 0 {
		args = append(args, "-Headers @{ "+strings.Join(others, "; ")+" }")
	}
	switch r.BodyKind {
	case "text", "form":
		args = append(args, "-Body "+psQuote(r.Body))
	case "file":
		args = append(args, "-InFile "+psQuote(r.File))
	case "multipart":
		args = append(args, "-Form @{ "+strings.Join(psParts(r.Parts), "; ")+" }")
	}
	return strings.Join(args, psContinuation)
}

func psParts(parts []engine.PreviewPart) []string {
	out := make([]string, len(parts))
	for i, p := range parts {
		value := psQuote(p.Value)
		if p.File != "" {
			value = "Get-Item -Path " + psQuote(p.File)
		}
		out[i] = psQuote(p.Name) + " = " + value
	}
	return out
}

func xh(r engine.PreviewRequest) string {
	head := "xh"
	if r.Method != "" && r.Method != http.MethodGet {
		head += " " + shellWord(r.Method)
	}
	args := []string{head + " " + shellQuote(r.URL)}
	for _, h := range r.Headers {
		args = append(args, shellQuote(h.Name+":"+xhValue(h.Value)))
	}
	switch r.BodyKind {
	case "text", "form":
		args = append(args, "--raw "+shellQuote(r.Body))
	case "file":
		args = append(args, "< "+shellQuote(r.File)) // xh reads a body from stdin
	case "multipart":
		args = append(args, "--multipart")
		for _, p := range r.Parts {
			args = append(args, shellQuote(xhPart(p)))
		}
	}
	return strings.Join(args, shellContinuation)
}

func xhPart(p engine.PreviewPart) string {
	if p.File == "" {
		return p.Name + "=" + xhValue(p.Value)
	}
	out := p.Name + "@" + p.File
	if p.ContentType != "" {
		out += ";type=" + p.ContentType
	}
	return out
}

// xhValue escapes a value for xh, which takes a backslash as an escape, and a leading @ or = as part of the separator:
// name=@file sends what the file holds.
func xhValue(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	if strings.HasPrefix(v, "@") || strings.HasPrefix(v, "=") {
		return `\` + v
	}
	return v
}
