package api

import (
	"net/http"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"github.com/yuudev14/ytsoar/docs"
	"github.com/yuudev14/ytsoar/internal/adapters/http/handlers"
	"github.com/yuudev14/ytsoar/internal/adapters/http/middleware"
	"github.com/yuudev14/ytsoar/internal/adapters/ws"
	"github.com/yuudev14/ytsoar/internal/domain"
)

type RouterConfig struct {
	// CORSOrigins is an exact allow-list. A wildcard is not possible: browsers refuse "*" with
	// credentials, and the refresh cookie makes every request credentialed.
	CORSOrigins []string
}

func NewRouter(
	cfg RouterConfig,
	playbookHandler *handlers.PlaybookHandler,
	connectorHandler *handlers.ConnectorHandler,
	authHandler *handlers.AuthHandler,
	adminHandler *handlers.AdminHandler,
	alertHandler *handlers.AlertHandler,
	incidentHandler *handlers.IncidentHandler,
	scheduleHandler *handlers.ScheduleHandler,
	agentHandler *handlers.AgentHandler,
	hub *ws.Hub,
	mcpHandler http.Handler,
	authMW gin.HandlerFunc,
	apiKeyMW gin.HandlerFunc,
	wsAuthMW gin.HandlerFunc,
	requirePermission middleware.PermissionMiddleware,
) *gin.Engine {
	app := gin.Default()

	app.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.CORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	docs.SwaggerInfo.BasePath = "./"

	apiGroup := app.Group("/api/v1")

	// login, refresh and logout must work without an access token
	authHandler.RegisterPublicRoutes(apiGroup)

	playbookHandler.RegisterWebhookRoutes(apiGroup, apiKeyMW, requirePermission)

	// the MCP handler signs the caller in and each tool checks its own grant, so it sits
	// outside the cookie-based group. GET and DELETE go to it too: the SDK answers 405.
	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		apiGroup.Handle(method, "/mcp", gin.WrapH(mcpHandler))
	}

	protected := apiGroup.Group("", authMW)

	// /me has no grant: every signed-in user must be able to read their own profile and
	// permissions
	authHandler.RegisterProtectedRoutes(protected)

	playbookHandler.RegisterRoutes(protected, requirePermission)
	connectorHandler.RegisterRoutes(protected, requirePermission)
	adminHandler.RegisterRoutes(protected, requirePermission)
	alertHandler.RegisterRoutes(protected, requirePermission)
	incidentHandler.RegisterRoutes(protected, requirePermission)
	scheduleHandler.RegisterRoutes(protected, requirePermission)
	agentHandler.RegisterRoutes(protected, requirePermission)

	app.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// the handshake authenticates with the refresh cookie, because a browser cannot set an
	// Authorization header on a WebSocket. The socket carries playbook status, so it needs the
	// same grant as reading playbooks.
	app.GET("/ws/playbook",
		wsAuthMW,
		requirePermission(domain.ModulePlaybooks, domain.ActionRead),
		hub.ServeWS)

	return app
}
