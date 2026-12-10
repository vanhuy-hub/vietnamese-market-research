package modules

import (
	"app/internal/handlers"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
)

type OSMModule struct {
	router routes.Router
}

func NewOSMModule(pool *pgxpool.Pool) *OSMModule {
	repository := repositories.NewSQLCOSMRepository(pool)
	service := services.NewOSMService(repository)
	handler := handlers.NewOSMHandler(service)
	return &OSMModule{router: routes.NewOSMRouter(handler)}
}

func (module *OSMModule) Router() routes.Router {
	return module.router
}
