package modules

import (
	"app/internal/handlers"
	"app/internal/middlewares"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/security"
	"app/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ChatModule struct {
	router routes.Router
}

func NewChatModule(pool *pgxpool.Pool, manager *security.TokenManager, answerers ...services.ConversationAnswerer) *ChatModule {
	return newChatModule(pool, middlewares.RequireAccessToken(manager), answerers...)
}

// NewBrowserChatModule accepts the existing HttpOnly auth cookie on chat only.
func NewBrowserChatModule(pool *pgxpool.Pool, manager *security.TokenManager, origins []string, answerers ...services.ConversationAnswerer) *ChatModule {
	return newChatModule(pool, middlewares.RequireChatSession(manager,origins),answerers...)
}

func newChatModule(pool *pgxpool.Pool, authenticate gin.HandlerFunc, answerers ...services.ConversationAnswerer) *ChatModule {
	repository := repositories.NewChatRepository(pool)
	service := services.NewChatService(repository)
	if len(answerers)>0 && answerers[0]!=nil { service.EnableSend(repository,answerers[0]) }
	handler := handlers.NewChatHandler(service)
	router := routes.NewChatRouter(handler, authenticate)
	return &ChatModule{router: router}
}

func (module *ChatModule) Router() routes.Router {
	return module.router
}
