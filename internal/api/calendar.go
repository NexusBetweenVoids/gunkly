package api

import (
	"net/http"
	"time"

	"github.com/NexusBetweenVoids/gunkly/internal/schedule"
	"github.com/NexusBetweenVoids/gunkly/internal/store"
)

// maxCalendarDays bounds a calendar query (inclusive range).
const maxCalendarDays = 62

type calendarEntry struct {
	ChoreID string   `json:"choreId"`
	Name    string   `json:"name"`
	AreaID  *string  `json:"areaId"`
	Dates   []string `json:"dates"` // local dates YYYY-MM-DD, ascending
}

// occurrencesIn lists the dates a chore falls due within [from, to]: all
// occurrences of calendar-anchored (from-scheduled) chores, only the next due
// date for one-off and from-completion chores.
func occurrencesIn(c store.Chore, from, to schedule.Date) []string {
	if c.NextDue.IsZero() {
		return nil
	}
	var out []string
	for _, d := range store.UpcomingDates(c, from, to) {
		out = append(out, d.String())
	}
	return out
}

func (s *Server) calendar(w http.ResponseWriter, r *http.Request, c *call) error {
	q := r.URL.Query()
	from, err1 := time.Parse(time.DateOnly, q.Get("from"))
	to, err2 := time.Parse(time.DateOnly, q.Get("to"))
	if err1 != nil || err2 != nil || to.Before(from) || to.Sub(from) >= maxCalendarDays*24*time.Hour || from.Year() < 1970 || to.Year() > 9000 {
		return errInvalid
	}
	fd, _ := schedule.ParseDate(q.Get("from"))
	td, _ := schedule.ParseDate(q.Get("to"))
	cs, err := s.st.ListChores(r.Context(), c.actor(), c.hh, false)
	if err != nil {
		return err
	}
	items := []calendarEntry{}
	for _, ch := range cs {
		ds := occurrencesIn(ch, fd, td)
		if len(ds) == 0 {
			continue
		}
		e := calendarEntry{ChoreID: ch.ID, Name: ch.Name, Dates: ds}
		if ch.AreaID != "" {
			e.AreaID = &ch.AreaID
		}
		items = append(items, e)
	}
	return ok(w, map[string]any{"from": q.Get("from"), "to": q.Get("to"), "items": items})
}
