package modules

import (
	"app/internal/handlers"
	"app/internal/repositories"
	"app/internal/routes"
	"app/internal/services"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PlanningModule struct { router routes.Router }
func NewPlanningModule(pool *pgxpool.Pool) *PlanningModule {
	repo:=repositories.NewSQLCPlanningRepository(pool)
	service:=services.NewPlanningService(repo)
	return &PlanningModule{router:routes.NewPlanningRouter(handlers.NewPlanningHandler(service))}
}
func (m *PlanningModule) Router() routes.Router {return m.router}
