package modules

import (
	"app/internal/handlers"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
)

type MarketModule struct {
	router  routes.Router
	handler *handlers.MarketHandler
	service *services.MarketService
}

func NewMarketModule(
	databasePool *pgxpool.Pool,
) *MarketModule {
	repository := repositories.NewSQLCMarketRepository(
		databasePool,
	)

	service := services.NewMarketService(repository)
	handler := handlers.NewMarketHandler(service)
	router := routes.NewMarketRouter(handler)

	return &MarketModule{
		router:  router,
		handler: handler,
		service: service,
	}
}

func (module *MarketModule) Router() routes.Router {
	return module.router
}
