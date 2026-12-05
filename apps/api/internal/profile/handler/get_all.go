package handler

import (
	"net/http"

	"fittracker-api/internal/profile/service"
	"fittracker-api/pkg/apperror"
	"fittracker-api/pkg/httpx"
)

// GetAll handles GET /api/profiles. It lists only the caller's own profile.
func GetAll(svc *service.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		profiles, err := svc.ListOwn(r.Context(), httpx.ProfileID(r))
		if err != nil {
			apperror.Write(w, err)
			return
		}

		httpx.JSONResponse(w, http.StatusOK, profiles)
	}
}
