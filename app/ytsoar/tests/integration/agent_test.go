package integration

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	agentTokens  = make(chan string, 8)
	agentRelease = make(chan struct{}, 1)
)

// fakeAgent speaks the SSE of the agent service. It holds "done" until the test releases it,
// so a test can see if the proxy flushes each event. The message "down" breaks the connection.
func fakeAgent() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body J
		_ = json.NewDecoder(r.Body).Decode(&body)
		agentTokens <- strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")

		if body["message"] == "down" {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: token\ndata: {\"text\":\"hi\"}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-agentRelease:
			fmt.Fprint(w, "event: done\ndata: {}\n\n")
		case <-r.Context().Done():
		}
	}))
}

func chatBody(message string) J {
	return J{"thread_id": uuid.NewString(), "message": message}
}

func TestAgentChat(t *testing.T) {
	const path = "/api/v1/agent/chat"

	t.Run("POST /api/v1/agent/chat", func(t *testing.T) {
		t.Run("returns 403 without the agent execute grant", func(t *testing.T) {
			roleID := admin(t).create(t, "/api/v1/roles", J{"name": unique("role"), "permissions": J{"agent": []string{"read"}}})["id"].(string)
			_, user := newUser(t, roleID)

			user.expect(t, http.StatusForbidden, http.MethodPost, path, chatBody("hi"))
		})

		t.Run("returns 400 when the body is not valid", func(t *testing.T) {
			admin(t).expectAll(t, []request{
				{"no message", http.MethodPost, path, J{"thread_id": uuid.NewString()}, http.StatusBadRequest},
				{"thread id is not a uuid", http.MethodPost, path, J{"thread_id": "x", "message": "hi"}, http.StatusBadRequest},
				{"context type is unknown", http.MethodPost, path, J{"thread_id": uuid.NewString(), "message": "hi", "context": J{"type": "user", "id": uuid.NewString()}}, http.StatusBadRequest},
			})
		})

		t.Run("streams each event as it comes and sends a fresh token of the user", func(t *testing.T) {
			c := admin(t)
			var buf bytes.Buffer
			require.NoError(t, json.NewEncoder(&buf).Encode(chatBody("hi")))
			res := c.send(t, http.MethodPost, path, &buf, "application/json")
			defer res.Body.Close()
			// a proxy that buffers makes the read below wait, so the timer ends the test
			defer time.AfterFunc(5*time.Second, func() { _ = res.Body.Close() }).Stop()
			// lets the fake finish the stream when the test fails early, so the handler returns
			t.Cleanup(func() {
				if t.Failed() {
					agentRelease <- struct{}{}
				}
			})

			require.Equal(t, http.StatusOK, res.StatusCode)
			assert.Equal(t, "text/event-stream", res.Header.Get("Content-Type"))
			reader := bufio.NewReader(res.Body)
			first, err := reader.ReadString('\n')
			require.NoError(t, err)
			assert.Equal(t, "event: token\n", first)

			agentRelease <- struct{}{}
			rest, err := io.ReadAll(reader)
			require.NoError(t, err)
			assert.Contains(t, string(rest), "event: done")

			agentToken := <-agentTokens
			assert.NotEqual(t, c.token, agentToken)
			forwarded := anonymous(t)
			forwarded.token = agentToken
			forwarded.get(t, "/api/v1/auth/me")
		})

		t.Run("returns 502 when the agent is down", func(t *testing.T) {
			admin(t).expect(t, http.StatusBadGateway, http.MethodPost, path, chatBody("down"))
			<-agentTokens
		})
	})
}

// chatOnce sends one chat that the fake agent finishes at once, and reads the whole stream.
func chatOnce(t *testing.T, c *client, threadID, message string) {
	t.Helper()
	agentRelease <- struct{}{}
	var buf bytes.Buffer
	require.NoError(t, json.NewEncoder(&buf).Encode(J{"thread_id": threadID, "message": message}))
	res := c.send(t, http.MethodPost, "/api/v1/agent/chat", &buf, "application/json")
	require.Equal(t, http.StatusOK, res.StatusCode)
	_, _ = io.Copy(io.Discard, res.Body)
	res.Body.Close()
	<-agentTokens
}

func TestAgentThreads(t *testing.T) {
	const path = "/api/v1/agent/threads"
	newAgentUser := func(t *testing.T) *client {
		roleID := admin(t).create(t, "/api/v1/roles", J{"name": unique("role"), "permissions": J{"agent": []string{"read", "execute"}}})["id"].(string)
		_, user := newUser(t, roleID)
		return user
	}

	t.Run("GET /api/v1/agent/threads", func(t *testing.T) {
		t.Run("returns 403 without the agent read grant", func(t *testing.T) {
			_, user := newUser(t)

			user.expect(t, http.StatusForbidden, http.MethodGet, path, nil)
		})

		t.Run("returns 400 when the limit is above 200", func(t *testing.T) {
			admin(t).expectAll(t, []request{
				{"limit is above 200", http.MethodGet, path + "?limit=201", nil, http.StatusBadRequest},
			})
		})

		t.Run("lists the sessions of the user, newest first, and keeps the first title", func(t *testing.T) {
			user, other := newAgentUser(t), newAgentUser(t)
			first, second := uuid.NewString(), uuid.NewString()
			chatOnce(t, user, first, "first  question")
			chatOnce(t, user, second, "other question")
			chatOnce(t, user, first, "a later message")

			page := user.get(t, path).(J)
			assert.EqualValues(t, 2, page["total"])
			sessions := items(page)
			require.Len(t, sessions, 2)
			assert.Equal(t, first, sessions[0].(J)["thread_id"])
			assert.Equal(t, "first question", sessions[0].(J)["title"])
			assert.Equal(t, second, sessions[1].(J)["thread_id"])

			paged := user.get(t, path+"?limit=1&offset=1").(J)
			assert.Equal(t, second, items(paged)[0].(J)["thread_id"])
			assert.EqualValues(t, 2, paged["total"])

			assert.EqualValues(t, 0, other.get(t, path).(J)["total"])
		})

		t.Run("saves no session when the agent is down", func(t *testing.T) {
			user := newAgentUser(t)

			user.expect(t, http.StatusBadGateway, http.MethodPost, "/api/v1/agent/chat", chatBody("down"))
			<-agentTokens

			assert.EqualValues(t, 0, user.get(t, path).(J)["total"])
		})
	})
}
