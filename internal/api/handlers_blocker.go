package api

import (
	"net/http"

	"schleuse/internal/blocker"
)

func (s *server) getBlocker(w http.ResponseWriter, r *http.Request) {
	st, err := s.Blocker.State()
	s.blockerResult(w, r, st, err)
}

func (s *server) putBlocker(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Allow    []string `json:"allow"`
		Disabled []string `json:"disabled"`
	}
	if err := decode(w, r, &in, false); err != nil {
		s.fail(w, r, err)
		return
	}
	st, err := s.Blocker.Save(in.Allow, in.Disabled)
	s.blockerResult(w, r, st, err)
}

func (s *server) refreshBlocker(w http.ResponseWriter, r *http.Request) {
	st, err := s.Blocker.Refresh()
	s.blockerResult(w, r, st, err)
}

func (s *server) blockerResult(w http.ResponseWriter, r *http.Request, st blocker.State, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}
