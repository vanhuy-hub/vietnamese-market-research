package modules

import (
	"app/internal/handlers"
	"app/internal/routes"
)

type HealthModule struct {
	router  routes.Router
	handler *handlers.HealthHandler
}

func NewHealthModule() *HealthModule {
	handler := handlers.NewHealthHandler()
	router := routes.NewHealthRouter(handler)
	return &HealthModule{
		handler: handler,
		router:  router,
	}
}

func (module *HealthModule) Router() routes.Router {
	return module.router
}
