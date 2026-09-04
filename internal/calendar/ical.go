// Package calendar renders matches as RFC 5545 iCalendar data.
package calendar

import (
	"fmt"
	"strings"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

// Render returns an iCalendar document containing matches with known kickoff
// times. Match instants are emitted in UTC so Apple Calendar can localize them.
func Render(matches []model.Match, generatedAt time.Time) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//atillalab/kickoff//EN\r\nCALSCALE:GREGORIAN\r\nMETHOD:PUBLISH\r\n")
	stamp := generatedAt.UTC().Format("20060102T150405Z")
	for _, m := range matches {
		if !m.HasKnownStartTime() {
			continue
		}
		start := m.StartTime.UTC()
		b.WriteString("BEGIN:VEVENT\r\n")
		b.WriteString("UID:" + escape(m.ID) + "@kickoff\r\n")
		b.WriteString("DTSTAMP:" + stamp + "\r\n")
		b.WriteString("DTSTART:" + start.Format("20060102T150405Z") + "\r\n")
		b.WriteString("DTEND:" + start.Add(2*time.Hour).Format("20060102T150405Z") + "\r\n")
		b.WriteString("SUMMARY:" + escape(m.Home.Name+" - "+m.Away.Name) + "\r\n")
		b.WriteString("DESCRIPTION:" + escape(fmt.Sprintf("League: %s\\nStatus: %s", m.Organization, m.Status)) + "\r\n")
		b.WriteString("END:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

func escape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, ";", `\;`)
	s = strings.ReplaceAll(s, ",", `\,`)
	return strings.ReplaceAll(s, "\n", `\n`)
}
