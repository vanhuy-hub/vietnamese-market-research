package modules

import "app/internal/routes"

type Module interface {
	Router() routes.Router
}
