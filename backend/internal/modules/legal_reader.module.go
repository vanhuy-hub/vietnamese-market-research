package modules

import (
	"app/internal/handlers"
	"app/internal/legalreader"
	dbgen "app/internal/platform/database/sqlc"
	"app/internal/routes"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/gin-gonic/gin"
)

type LegalReaderModule struct {router routes.Router}
type legalReaderRoutes struct {h *handlers.LegalReaderHandler}

func NewLegalReaderModule(pool *pgxpool.Pool) *LegalReaderModule {
	service:=legalreader.New(dbgen.New(pool))
	return &LegalReaderModule{router:legalReaderRoutes{handlers.NewLegalReaderHandler(service)}}
}

func (m *LegalReaderModule) Router() routes.Router {return m.router}

func (r legalReaderRoutes) Register(v1 *gin.RouterGroup) {
	v1.GET("/legal/documents",r.h.List)
	v1.GET("/legal/documents/:key",r.h.Detail)
	v1.GET("/legal/documents/:key/sections/:sectionKey",r.h.Section)
}

