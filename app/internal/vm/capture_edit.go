// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"path"
	"strings"
)

var (
	errCaptureEmptyMessage = errors.New("type the message to add")
	errCaptureFile         = errors.New("name a CSV file inside the collection, for example captures/orders.csv")
)

// CaptureFile makes the name of a capture file as the library wants it: a CSV, with forward slashes, inside the
// collection. The library checks again where it is written.
func CaptureFile(name string) (string, error) {
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, "/"))
	if name == "" {
		return "", errCaptureFile
	}
	clean := path.Clean(name)
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || !strings.HasSuffix(strings.ToLower(clean), ".csv") {
		return "", errCaptureFile
	}
	return clean, nil
}

// CaptureFileFor suggests where to save the recording of the request called name: captures/<name>.csv.
func CaptureFileFor(name string) string {
	var b strings.Builder
	dash := true
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	stem := strings.Trim(b.String(), "-")
	if stem == "" {
		stem = "messages"
	}
	return "captures/" + stem + ".csv"
}

// editable says the messages may be changed now: a recording is kept, and the worker is not using it.
func (c *Capture) editable() bool { return c.phase == CaptureRecorded && c.busy == "" }

// edited notes that the list changed: what was saved or checked is no longer what the list says.
func (c *Capture) edited() {
	c.rev++
	c.report = nil
	c.problem = ""
	c.useData = false
	c.changed()
}

func (c *Capture) row(id int) int {
	for i, r := range c.rows {
		if r.ID == id {
			return i
		}
	}
	return -1
}

// SetBody changes the text of a message. A recorded message that is changed is marked edited, and is recorded again
// when its text is put back as it arrived.
func (c *Capture) SetBody(id int, body string) {
	i := c.row(id)
	if i < 0 || !c.editable() || c.rows[i].Body == body {
		return
	}
	r := &c.rows[i]
	r.Body = body
	switch {
	case r.Origin == OriginAdded:
	case body == r.Original:
		r.Origin = OriginRecorded
	default:
		r.Origin = OriginEdited
	}
	c.edited()
}

// Undo puts an edited message back as it arrived.
func (c *Capture) Undo(id int) {
	if i := c.row(id); i >= 0 && c.rows[i].Origin == OriginEdited {
		c.SetBody(id, c.rows[i].Original)
	}
}

// SetInclude ticks a message on or off: an unticked one is neither sent nor saved.
func (c *Capture) SetInclude(id int, on bool) {
	i := c.row(id)
	if i < 0 || !c.editable() || c.rows[i].Include == on {
		return
	}
	c.rows[i].Include = on
	c.edited()
}

// Remove takes a message out of the list.
func (c *Capture) Remove(id int) {
	i := c.row(id)
	if i < 0 || !c.editable() {
		return
	}
	c.rows = append(c.rows[:i:i], c.rows[i+1:]...)
	c.edited()
}

// Add puts a message of the person's own after the message with id after, or at the end when after is 0 or unknown.
// The text is sent as it is written.
func (c *Capture) Add(after int, body string) error {
	if !c.editable() {
		return errors.New("there is no recording to add to")
	}
	if strings.TrimSpace(body) == "" {
		return errCaptureEmptyMessage
	}
	c.nextID++
	row := CapturedRow{ID: c.nextID, At: c.now(), Type: "added", Body: body, Origin: OriginAdded, Include: true}
	at := len(c.rows)
	if i := c.row(after); i >= 0 {
		at = i + 1
	}
	c.rows = append(c.rows[:at:at], append([]CapturedRow{row}, c.rows[at:]...)...)
	c.page = at / CapturePageSize // show what was just added
	c.edited()
	return nil
}

// Discard throws the recording away, stopping it or a send first. The saved file stays where it is.
func (c *Capture) Discard() {
	if c.phase == CaptureIdle {
		return
	}
	if c.stopTick != nil {
		c.stopTick()
		c.stopTick = nil
	}
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.live.KeepFull(false)
	c.gen++
	c.phase, c.rows, c.limits, c.stopped, c.partial, c.bytes, c.page = CaptureIdle, nil, CaptureLimits{}, "", 0, 0, 0
	c.file, c.problem, c.busy, c.report, c.rev, c.savedRev, c.useData = "", "", "", nil, 0, 0, false
	c.changed()
}
