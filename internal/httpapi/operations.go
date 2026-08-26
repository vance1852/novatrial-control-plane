package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/middleware"
	"github.com/vance1852/novatrial-control-plane/internal/service"
)

func principal(request *http.Request) auth.Principal {
	value, _ := middleware.PrincipalFrom(request.Context())
	return value
}
func version(request *http.Request) (int64, error) {
	return strconv.ParseInt(request.URL.Query().Get("version"), 10, 64)
}
func (api *API) createTrial(writer http.ResponseWriter, request *http.Request) {
	var input service.CreateTrialInput
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	input.RequestID = middleware.RequestIDFrom(request.Context())
	item, err := api.service.CreateTrial(request.Context(), principal(request), input)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusCreated, item)
}
func (api *API) activateTrial(writer http.ResponseWriter, request *http.Request) {
	expected, err := version(request)
	if err != nil {
		fail(writer, request, apperr.New(apperr.CodeInvalid, "version is required"))
		return
	}
	err = api.service.ActivateTrial(request.Context(), principal(request), request.PathValue("id"), middleware.RequestIDFrom(request.Context()), expected)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusNoContent, nil)
}
func (api *API) listTrials(writer http.ResponseWriter, request *http.Request) {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(request.URL.Query().Get("offset"))
	page, err := api.service.ListTrials(request.Context(), service.TrialListOptions{Status: request.URL.Query().Get("status"), Search: request.URL.Query().Get("search"), Limit: limit, Offset: offset, Descending: request.URL.Query().Get("order") == "desc"})
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusOK, page)
}
func (api *API) createSite(writer http.ResponseWriter, request *http.Request) {
	var input service.CreateSiteInput
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	input.RequestID = middleware.RequestIDFrom(request.Context())
	item, err := api.service.CreateSite(request.Context(), principal(request), input)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusCreated, item)
}
func (api *API) activateSite(writer http.ResponseWriter, request *http.Request) {
	expected, err := version(request)
	if err != nil {
		fail(writer, request, apperr.New(apperr.CodeInvalid, "version is required"))
		return
	}
	err = api.service.ActivateSite(request.Context(), principal(request), request.PathValue("id"), middleware.RequestIDFrom(request.Context()), expected)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusNoContent, nil)
}
func (api *API) enroll(writer http.ResponseWriter, request *http.Request) {
	var input service.EnrollInput
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	input.IdempotencyKey = request.Header.Get("Idempotency-Key")
	input.RequestID = middleware.RequestIDFrom(request.Context())
	item, err := api.service.Enroll(request.Context(), principal(request), input)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusCreated, item)
}
func (api *API) collectSpecimen(writer http.ResponseWriter, request *http.Request) {
	var input service.CollectSpecimenInput
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	input.RequestID = middleware.RequestIDFrom(request.Context())
	if input.CollectedAt.IsZero() {
		input.CollectedAt = time.Now().UTC()
	}
	item, err := api.service.CollectSpecimen(request.Context(), principal(request), input)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusCreated, item)
}
func (api *API) createShipment(writer http.ResponseWriter, request *http.Request) {
	var input service.CreateShipmentInput
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	input.RequestID = middleware.RequestIDFrom(request.Context())
	item, err := api.service.CreateShipment(request.Context(), principal(request), input)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusCreated, item)
}
func (api *API) addShipmentItem(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		SpecimenID string `json:"specimen_id"`
	}
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	err := api.service.AddShipmentItem(request.Context(), principal(request), request.PathValue("id"), input.SpecimenID, middleware.RequestIDFrom(request.Context()))
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusNoContent, nil)
}
func (api *API) sealShipment(writer http.ResponseWriter, request *http.Request) {
	expected, err := version(request)
	if err != nil {
		fail(writer, request, apperr.New(apperr.CodeInvalid, "version is required"))
		return
	}
	err = api.service.SealShipment(request.Context(), principal(request), request.PathValue("id"), middleware.RequestIDFrom(request.Context()), expected)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusNoContent, nil)
}
func (api *API) decideQuality(writer http.ResponseWriter, request *http.Request) {
	var input service.QualityDecisionInput
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	input.RequestID = middleware.RequestIDFrom(request.Context())
	if err := api.service.DecideQuality(request.Context(), principal(request), input); err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusNoContent, nil)
}
func (api *API) createRelease(writer http.ResponseWriter, request *http.Request) {
	var input struct {
		TrialID       string `json:"trial_id"`
		CohortKey     string `json:"cohort_key"`
		RequiredVotes int    `json:"required_votes"`
	}
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	id, err := api.service.CreateRelease(request.Context(), principal(request), input.TrialID, input.CohortKey, middleware.RequestIDFrom(request.Context()), input.RequiredVotes)
	if err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusCreated, map[string]string{"id": id})
}
func (api *API) voteRelease(writer http.ResponseWriter, request *http.Request) {
	var input service.ReleaseVoteInput
	if err := decode(writer, request, &input); err != nil {
		fail(writer, request, err)
		return
	}
	input.ReleaseID = request.PathValue("id")
	input.RequestID = middleware.RequestIDFrom(request.Context())
	if err := api.service.VoteRelease(request.Context(), principal(request), input); err != nil {
		fail(writer, request, err)
		return
	}
	respond(writer, http.StatusNoContent, nil)
}
