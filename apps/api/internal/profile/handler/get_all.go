package handler

import (
	"errors"
	"net/http"

	"fittracker-api/internal/profile"
	"fittracker-api/internal/profile/service"
	"fittracker-api/pkg/apperror"
	"fittracker-api/pkg/httpx"
)

// GetAll handles GET /api/profiles. It lists only the caller's own profile.
func GetAll(svc *service.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result := []profile.Profile{}

		if profileID := httpx.ProfileID(r); profileID != "" {
			found, err := svc.GetByID(r.Context(), profileID)
			switch {
			case err == nil:
				result = append(result, *found)
			case errors.Is(err, profile.ErrProfileNotFound):
			default:
				apperror.Write(w, err)
				return
			}
		}

		httpx.JSONResponse(w, http.StatusOK, result)
	}
}
