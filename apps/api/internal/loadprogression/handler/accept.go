package handler

import (
	"net/http"

	"fittracker-api/internal/loadprogression/service"
	"fittracker-api/pkg/apperror"
	"fittracker-api/pkg/httpx"
)

// Accept handles POST /api/profiles/{profileId}/workouts/{workoutId}/load-suggestions/{suggestionId}/accept.
func Accept(svc *service.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result, err := svc.Accept(
			r.Context(),
			r.PathValue("profileId"),
			r.PathValue("workoutId"),
			r.PathValue("suggestionId"),
		)
		if err != nil {
			apperror.Write(w, err)
			return
		}

		httpx.JSONResponse(w, http.StatusOK, result)
	}
}
