// Kết nối endpoint khách với cùng engine đang dùng cho chat tài khoản.
package modules

import (
    "app/internal/assistant"
    "app/internal/handlers"
    "app/internal/routes"
    "app/internal/services"
)

type GuestAssistantModule struct { router routes.Router }

func NewGuestAssistantModule(legacy *assistant.Service, answerer services.ConversationAnswerer, secret string) *GuestAssistantModule {
    handler := handlers.NewGuestAssistantHandler(legacy, answerer, secret)
    return &GuestAssistantModule{router: routes.NewGuestAssistantRouter(handler)}
}

func (m *GuestAssistantModule) Router() routes.Router { return m.router }
