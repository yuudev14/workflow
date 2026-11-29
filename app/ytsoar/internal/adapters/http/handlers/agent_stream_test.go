package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReplyCollector(t *testing.T) {
	const stream = "event: token\ndata: {\"text\":\"Hello \"}\n\n" +
		"event: tool\ndata: {\"name\":\"get_alert\",\"status\":\"success\"}\n\n" +
		"event: token\ndata: {\"text\":\"world\"}\n\n" +
		"event: done\ndata: {}\n\n"

	t.Run("joins the tokens and sees the done event", func(t *testing.T) {
		var collector replyCollector
		_, _ = collector.Write([]byte(stream))

		reply, done := collector.Reply()
		assert.Equal(t, "Hello world", reply)
		assert.True(t, done)
	})

	t.Run("gives the same answer when a read cuts the stream in any place", func(t *testing.T) {
		for cut := 1; cut < len(stream); cut++ {
			var collector replyCollector
			_, _ = collector.Write([]byte(stream[:cut]))
			_, _ = collector.Write([]byte(stream[cut:]))

			reply, done := collector.Reply()
			assert.Equal(t, "Hello world", reply, "cut at %d", cut)
			assert.True(t, done, "cut at %d", cut)
		}
	})

	t.Run("is not done when the stream stops before the done event", func(t *testing.T) {
		var collector replyCollector
		_, _ = collector.Write([]byte("event: token\ndata: {\"text\":\"Hel\"}\n\nevent: token\ndata: {\"te"))

		reply, done := collector.Reply()
		assert.Equal(t, "Hel", reply)
		assert.False(t, done)
	})

	t.Run("is not done after an error event", func(t *testing.T) {
		var collector replyCollector
		_, _ = collector.Write([]byte("event: token\ndata: {\"text\":\"Hi\"}\n\nevent: error\ndata: {\"message\":\"x\"}\n\n"))

		_, done := collector.Reply()
		assert.False(t, done)
	})
}
