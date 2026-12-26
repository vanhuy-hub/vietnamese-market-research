package modules

import (
	"app/internal/handlers"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/services"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MapSearchModule struct { router routes.Router }
func NewMapSearchModule(pool *pgxpool.Pool, vietmapAPIKey string, placeDailyLimit ...int) *MapSearchModule {
	repo := repositories.NewSQLCMapSearchRepository(pool)
	service := services.NewMapSearchService(repo, vietmapAPIKey, placeDailyLimit...)
	return NewMapSearchModuleWithService(service)
}

// NewMapSearchModuleWithService reuses the provider client and signed tokens across HTTP and MCP.
func NewMapSearchModuleWithService(service *services.MapSearchService) *MapSearchModule {
	return &MapSearchModule{router:routes.NewMapSearchRouter(handlers.NewMapSearchHandler(service))}
}
func (m *MapSearchModule) Router() routes.Router { return m.router }
