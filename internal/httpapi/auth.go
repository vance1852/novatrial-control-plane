package httpapi

import (
	"net/http"

	"github.com/vance1852/novatrial-control-plane/internal/middleware"
)

func (api *API) health(writer http.ResponseWriter, request *http.Request) {
	respond(writer, http.StatusOK, map[string]string{"status": "alive"})
}
func (api *API) ready(writer http.ResponseWriter, request *http.Request) {
	if err := api.database.Ready(request.Context()); err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusOK, map[string]string{"status": "ready"})
}
func (api *API) login(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	session, err := api.auth.Login(request.Context(), input.Email, input.Password, middleware.RequestIDFrom(request.Context()))
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusOK, map[string]any{"token": session.Token, "expires_at": session.Principal.ExpiresAt, "role": session.Principal.Role})
}
func (api *API) logout(writer http.ResponseWriter, request *http.Request) {
	if err := api.auth.Logout(request.Context(), bearer(request)); err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusNoContent, nil)
}
