package handlers

import (
	"bytes"
	"encoding/json"
	"strings"
)

// replyCollector gets the same bytes that go to the browser and keeps the text of the answer.
// A read can cut an event in any place, so it joins the lines of each event itself.
type replyCollector struct {
	pending []byte
	text    strings.Builder
	done    bool
}

// Write never fails. It makes the collector an io.Writer.
func (c *replyCollector) Write(p []byte) (int, error) {
	c.pending = append(c.pending, p...)
	for {
		end := bytes.Index(c.pending, []byte("\n\n"))
		if end < 0 {
			return len(p), nil
		}
		c.handle(string(c.pending[:end]))
		c.pending = c.pending[end+2:]
	}
}

func (c *replyCollector) handle(block string) {
	var name, data string
	for line := range strings.SplitSeq(block, "\n") {
		if value, ok := strings.CutPrefix(line, "event: "); ok {
			name = value
		}
		if value, ok := strings.CutPrefix(line, "data: "); ok {
			data = value
		}
	}

	switch name {
	case "token":
		var payload struct {
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(data), &payload) == nil {
			c.text.WriteString(payload.Text)
		}
	case "done":
		c.done = true
	}
}

// Reply returns the answer. It is false when the stream did not end with a done event.
func (c *replyCollector) Reply() (string, bool) {
	return c.text.String(), c.done
}
