package calendar

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

func TestRender(t *testing.T) {
	start := time.Date(2026, 9, 4, 19, 0, 0, 0, time.UTC)
	got := Render([]model.Match{{ID: "match-1", Organization: model.OrganizationPremierLeague,
		Home: model.NewTeam("Arsenal"), Away: model.NewTeam("Chelsea"), StartTime: &start, Status: model.StatusScheduled},
		{ID: "match-2", Home: model.NewTeam("TBD"), Away: model.NewTeam("Later")}}, start)
	for _, want := range []string{"BEGIN:VCALENDAR\r\n", "UID:match-1@kickoff\r\n", "DTSTART:20260904T190000Z\r\n", "DTEND:20260904T210000Z\r\n", "SUMMARY:Arsenal - Chelsea\r\n", "END:VCALENDAR\r\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("calendar missing %q", want)
		}
	}
	if strings.Count(got, "BEGIN:VEVENT") != 1 {
		t.Errorf("got %d events, want 1", strings.Count(got, "BEGIN:VEVENT"))
	}
}

func TestParseSelection(t *testing.T) {
	got, err := ParseSelection("1,3-5,5", 6)
	if err != nil {
		t.Fatal(err)
	}
	want := []int{1, 3, 4, 5}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, err := ParseSelection("0", 2); err == nil {
		t.Error("expected bounds error")
	}
}
