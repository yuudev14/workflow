package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/yuudev14/ytsoar/internal/adapters/http/middleware"
	rest "github.com/yuudev14/ytsoar/internal/adapters/http/rests"
	"github.com/yuudev14/ytsoar/internal/application/agentthreads"
	"github.com/yuudev14/ytsoar/internal/domain"
	"github.com/yuudev14/ytsoar/internal/logger"
)

type AccessTokenIssuer interface {
	IssueAccessToken(user domain.AuthUser) (string, error)
}

type AgentChat interface {
	Chat(ctx context.Context, token string, body []byte) (io.ReadCloser, error)
}

type AgentHandler struct {
	logger  logger.Logger
	tokens  AccessTokenIssuer
	agent   AgentChat
	threads *agentthreads.Service
}

func NewAgentHandler(log logger.Logger, tokens AccessTokenIssuer, agent AgentChat, threads *agentthreads.Service) *AgentHandler {
	return &AgentHandler{logger: log, tokens: tokens, agent: agent, threads: threads}
}

type OpenRecord struct {
	Type string `json:"type" binding:"required,oneof=alert incident playbook"`
	ID   string `json:"id" binding:"required,uuid"`
}

// ChatPayload is what the UI sends.
type ChatPayload struct {
	ThreadID string      `json:"thread_id" binding:"required,uuid"`
	Message  string      `json:"message" binding:"required,max=8000"`
	Context  *OpenRecord `json:"context"`
}

// agentRequest is what the agent reads. The agent keeps nothing, so it gets the history.
type agentRequest struct {
	Message string         `json:"message"`
	History []agentMessage `json:"history"`
	Context *OpenRecord    `json:"context,omitempty"`
}

type agentMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (h *AgentHandler) RegisterRoutes(
	route *gin.RouterGroup,
	requirePermission middleware.PermissionMiddleware,
) {
	route.POST("agent/chat", requirePermission(domain.ModuleAgent, domain.ActionExecute), h.Chat)
	route.GET("agent/threads", requirePermission(domain.ModuleAgent, domain.ActionRead), h.ListThreads)
	route.GET("agent/threads/:thread_id", requirePermission(domain.ModuleAgent, domain.ActionRead), h.GetThread)
}

func (h *AgentHandler) ListThreads(c *gin.Context) {
	response := rest.Response{C: c}

	var query agentthreads.ListQuery
	if ok, code, err := rest.BindQueryAndValidate(c, &query); !ok {
		response.ResponseError(code, err)
		return
	}
	user, ok := middleware.CurrentUser(c)
	if !ok {
		response.ResponseError(http.StatusUnauthorized, "unauthorized")
		return
	}
	list, err := h.threads.List(c.Request.Context(), user.ID, query)
	if err != nil {
		response.Fail(h.logger, err)
		return
	}
	response.ResponseSuccess(list)
}

func (h *AgentHandler) GetThread(c *gin.Context) {
	response := rest.Response{C: c}

	threadID, ok := pathUUID(c, "thread_id")
	if !ok {
		return
	}
	user, ok := middleware.CurrentUser(c)
	if !ok {
		response.ResponseError(http.StatusUnauthorized, "unauthorized")
		return
	}
	thread, err := h.threads.Get(c.Request.Context(), user.ID, threadID)
	if err != nil {
		response.Fail(h.logger, err)
		return
	}
	response.ResponseSuccess(thread)
}

func (h *AgentHandler) Chat(c *gin.Context) {
	response := rest.Response{C: c}

	var payload ChatPayload
	if ok, code, err := rest.BindFormAndValidate(c, &payload); !ok {
		response.ResponseError(code, err)
		return
	}
	user, ok := middleware.CurrentUser(c)
	if !ok {
		response.ResponseError(http.StatusUnauthorized, "unauthorized")
		return
	}
	threadID, err := uuid.Parse(payload.ThreadID)
	if err != nil {
		response.ResponseError(http.StatusBadRequest, "thread_id must be a uuid")
		return
	}

	// a chat without its history would answer without its context, so a failure stops the chat
	history, err := h.threads.History(c.Request.Context(), user.ID, threadID)
	if err != nil {
		response.Fail(h.logger, err)
		return
	}
	earlier := make([]agentMessage, len(history))
	for i, message := range history {
		earlier[i] = agentMessage{Role: message.Role, Content: message.Content}
	}
	body, err := json.Marshal(agentRequest{Message: payload.Message, History: earlier, Context: payload.Context})
	if err != nil {
		response.Fail(h.logger, err)
		return
	}

	accessToken, err := h.tokens.IssueAccessToken(user)
	if err != nil {
		response.Fail(h.logger, err)
		return
	}
	stream, err := h.agent.Chat(c.Request.Context(), accessToken, body)
	if err != nil {
		response.Fail(h.logger, err)
		return
	}
	defer stream.Close()

	// the list must not stop a chat, so a failed save is only logged. The reply is then not saved.
	saved := true
	if err := h.threads.Begin(c.Request.Context(), user.ID, threadID, payload.Message); err != nil {
		saved = false
		h.logger.Errorw("could not save the chat message", "err", err)
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	var collector replyCollector
	buf := make([]byte, 4096)
	for {
		n, err := stream.Read(buf)
		if n > 0 {
			_, _ = collector.Write(buf[:n])
			// a write error means the browser left, so return to stop the agent
			if _, werr := c.Writer.Write(buf[:n]); werr != nil {
				return
			}
			c.Writer.Flush()
		}
		if err == nil {
			continue
		}
		if err == io.EOF {
			h.saveReply(c, user.ID, threadID, &collector, saved)
			return
		}
		// the status is sent already, so a broken stream can only end with an error event
		if c.Request.Context().Err() == nil {
			h.logger.Errorw("agent stream failed", "err", err)
			_, _ = c.Writer.WriteString("event: error\ndata: {\"message\":\"the assistant failed\"}\n\n")
			c.Writer.Flush()
		}
		return
	}
}

// saveReply keeps the answer only when the stream ended with a done event.
func (h *AgentHandler) saveReply(c *gin.Context, userID, threadID uuid.UUID, collector *replyCollector, saved bool) {
	reply, done := collector.Reply()
	if !saved || !done {
		return
	}
	if err := h.threads.Reply(context.WithoutCancel(c.Request.Context()), userID, threadID, reply); err != nil {
		h.logger.Errorw("could not save the chat reply", "err", err)
	}
}
