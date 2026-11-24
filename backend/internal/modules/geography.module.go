package modules

import (
	"app/internal/handlers"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
)

type GeographyModule struct {
	router  routes.Router
	handler *handlers.GeographyHandler
	service *services.GeographyService
}

func NewGeographyModule(
	databasePool *pgxpool.Pool,
) *GeographyModule {
	repository := repositories.NewSQLCGeographyRepository(
		databasePool,
	)

	service := services.NewGeographyService(repository)
	handler := handlers.NewGeographyHandler(service)
	router := routes.NewGeographyRouter(handler)

	return &GeographyModule{
		router:  router,
		handler: handler,
		service: service,
	}
}

func (module *GeographyModule) Router() routes.Router {
	return module.router
}
