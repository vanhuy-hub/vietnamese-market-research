package modules

import (
    "app/internal/handlers"
    "app/internal/repositories"
    "app/internal/routes"
    "app/internal/services"
    "github.com/jackc/pgx/v5/pgxpool"
)

type EnterpriseModule struct { router routes.Router }

func NewEnterpriseModule(pool *pgxpool.Pool) *EnterpriseModule {
    repository := repositories.NewSQLCEnterpriseRepository(pool)
    service := services.NewEnterpriseService(repository)
    handler := handlers.NewEnterpriseHandler(service)
    return &EnterpriseModule{router: routes.NewEnterpriseRouter(handler)}
}

func (m *EnterpriseModule) Router() routes.Router { return m.router }
