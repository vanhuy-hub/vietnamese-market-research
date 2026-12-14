package modules

import (
	"app/internal/handlers"
	"app/internal/middlewares"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/security"
	"app/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ChatModule struct {
	router routes.Router
}

func NewChatModule(pool *pgxpool.Pool, manager *security.TokenManager, answerers ...services.ConversationAnswerer) *ChatModule {
	repository := repositories.NewChatRepository(pool)
	service := services.NewChatService(repository)
	if len(answerers)>0 && answerers[0]!=nil { service.EnableSend(repository,answerers[0]) }
	handler := handlers.NewChatHandler(service)
	router := routes.NewChatRouter(handler, middlewares.RequireAccessToken(manager))
	return &ChatModule{router: router}
}

func (module *ChatModule) Router() routes.Router {
	return module.router
}
