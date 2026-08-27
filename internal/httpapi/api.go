package httpapi

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"github.com/vance1852/novatrial-control-plane/internal/middleware"
	"github.com/vance1852/novatrial-control-plane/internal/service"
)

type API struct {
	auth     *auth.Service
	service  *service.Service
	database *database.Database
	logger   *slog.Logger
}

func New(authService *auth.Service, operations *service.Service, database *database.Database, logger *slog.Logger) http.Handler {
	api := &API{auth: authService, service: operations, database: database, logger: logger}
	routes := http.NewServeMux()
	routes.HandleFunc("GET /healthz", api.health)
	routes.HandleFunc("GET /readyz", api.ready)
	routes.HandleFunc("POST /api/login", api.login)
	protected := http.NewServeMux()
	protected.HandleFunc("POST /api/logout", api.logout)
	protected.HandleFunc("GET /api/trials", api.listTrials)
	protected.HandleFunc("POST /api/trials", api.createTrial)
	protected.HandleFunc("POST /api/trials/{id}/activate", api.activateTrial)
	protected.HandleFunc("POST /api/sites", api.createSite)
	protected.HandleFunc("POST /api/sites/{id}/activate", api.activateSite)
	protected.HandleFunc("POST /api/enrollments", api.enroll)
	protected.HandleFunc("POST /api/specimens", api.collectSpecimen)
	protected.HandleFunc("POST /api/shipments", api.createShipment)
	protected.HandleFunc("POST /api/shipments/{id}/items", api.addShipmentItem)
	protected.HandleFunc("POST /api/shipments/{id}/seal", api.sealShipment)
	protected.HandleFunc("POST /api/quality-decisions", api.decideQuality)
	protected.HandleFunc("POST /api/releases", api.createRelease)
	protected.HandleFunc("POST /api/releases/{id}/votes", api.voteRelease)
	routes.Handle("/api/", middleware.Authenticate(authService, protected))
	var handler http.Handler = routes
	handler = middleware.AccessLog(logger, handler)
	handler = middleware.Recover(logger, handler)
	handler = middleware.RequestID(handler)
	return handler
}

func bearer(request *http.Request) string {
	return strings.TrimSpace(strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer "))
}
