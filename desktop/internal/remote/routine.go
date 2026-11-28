package remote

import (
	"encoding/json"
	"net/http"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func (s *Server) handleGetRoutine(w http.ResponseWriter, r *http.Request) {
	plan, err := s.backend.GetRoutineDay(r.URL.Query().Get("date"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// The phone plan displays the scheduled entries.
	writeJSON(w, http.StatusOK, struct {
		Date       string              `json:"date"`
		MinimumDay bool                `json:"minimumDay"`
		Items      []model.RoutineItem `json:"items"`
	}{plan.Date, plan.MinimumDay, plan.Items})
}

func (s *Server) handleRoutineCheckIn(w http.ResponseWriter, r *http.Request) {
	var checkIn model.RoutineCheckIn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&checkIn); err != nil {
		writeError(w, http.StatusBadRequest, "invalid check-in")
		return
	}
	if err := s.backend.SetRoutineCheckIn(checkIn.GoalID, checkIn.Date, checkIn.Action); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

func (s *Server) handleRoutineMinimum(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Date    string `json:"date"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid busy-day plan")
		return
	}
	if err := s.backend.SetRoutineMinimumDay(body.Date, body.Enabled); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

func (s *Server) handleRoutineFocus(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind    string `json:"kind"`
		Key     string `json:"key"`
		Minutes int    `json:"minutes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid focus target")
		return
	}
	snap, err := s.backend.StartRoutineFocus(body.Kind, body.Key, body.Minutes)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}
