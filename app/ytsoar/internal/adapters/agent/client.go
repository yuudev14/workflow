package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yuudev14/ytsoar/internal/domain/apperr"
)

type Client struct {
	baseURL string
	// no Timeout: a chat stream can be long, and the request context stops it
	http *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{}}
}

// Chat sends one message to the agent as the user and returns the SSE stream. The caller
// closes it.
func (c *Client) Chat(ctx context.Context, token string, body []byte) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, apperr.Wrap(apperr.Unavailable, "agent unavailable", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, apperr.Wrap(apperr.Unavailable, "agent unavailable", fmt.Errorf("agent status %d", resp.StatusCode))
	}
	return resp.Body, nil
}
