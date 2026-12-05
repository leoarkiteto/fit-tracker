package handler

import (
	"net/http"

	"fittracker-api/internal/loadprogression/service"
	"fittracker-api/pkg/apperror"
	"fittracker-api/pkg/httpx"
)

// GetApplied handles GET /api/profiles/{profileId}/workouts/{workoutId}/load-suggestions/applied.
func GetApplied(svc *service.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result, err := svc.ListApplied(r.Context(), r.PathValue("profileId"), r.PathValue("workoutId"))
		if err != nil {
			apperror.Write(w, err)
			return
		}

		httpx.JSONResponse(w, http.StatusOK, result)
	}
}
