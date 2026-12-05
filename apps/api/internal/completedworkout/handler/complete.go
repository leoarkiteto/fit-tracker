package handler

import (
	"encoding/json"
	"net/http"

	"fittracker-api/internal/completedworkout"
	"fittracker-api/internal/completedworkout/service"
	"fittracker-api/pkg/apperror"
	"fittracker-api/pkg/httpx"
)

// completeSchema is the request body of POST /api/profiles/{profileId}/completed-workouts.
// SessionID, Feedback and Exercises are optional.
type completeSchema struct {
	WorkoutID       string                              `json:"workoutId"`
	DurationSeconds int                                 `json:"durationSeconds"`
	SessionID       *string                             `json:"sessionId"`
	Feedback        *string                             `json:"feedback"`
	Exercises       []completedworkout.ExecutedExercise `json:"exercises"`
}

// Complete handles POST /api/profiles/{profileId}/completed-workouts. It
// answers 201 with the new entry, or 200 with the stored one when the session
// id was already recorded for the profile.
func Complete(svc *service.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body completeSchema
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		result, created, err := svc.Complete(
			r.Context(),
			r.PathValue("profileId"),
			service.CompleteInput{
				WorkoutID:       body.WorkoutID,
				DurationSeconds: body.DurationSeconds,
				SessionID:       body.SessionID,
				Feedback:        body.Feedback,
				Exercises:       body.Exercises,
			},
		)
		if err != nil {
			apperror.Write(w, err)
			return
		}

		status := http.StatusCreated
		if !created {
			status = http.StatusOK
		}

		httpx.JSONResponse(w, status, result)
	}
}
