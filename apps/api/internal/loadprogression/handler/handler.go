// Package handler exposes the load-suggestion use cases over HTTP.
package handler

import (
	"net/http"

	"fittracker-api/internal/loadprogression/service"
	"fittracker-api/pkg/auth"
	"fittracker-api/pkg/httpx"
)

// Router registers the load-suggestion routes on mux.
func Router(mux *http.ServeMux, signer *auth.Signer, svc *service.Service) {
	mux.HandleFunc(
		"GET /api/profiles/{profileId}/workouts/{workoutId}/load-suggestions",
		httpx.RequireAuth(signer, GetPending(svc)),
	)
	mux.HandleFunc(
		"GET /api/profiles/{profileId}/workouts/{workoutId}/load-suggestions/applied",
		httpx.RequireAuth(signer, GetApplied(svc)),
	)
	mux.HandleFunc(
		"POST /api/profiles/{profileId}/workouts/{workoutId}/load-suggestions/{suggestionId}/accept",
		httpx.RequireAuth(signer, Accept(svc)),
	)
	mux.HandleFunc(
		"POST /api/profiles/{profileId}/workouts/{workoutId}/load-suggestions/{suggestionId}/reject",
		httpx.RequireAuth(signer, Reject(svc)),
	)
}
