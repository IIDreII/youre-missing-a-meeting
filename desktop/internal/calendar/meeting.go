package calendar

import "time"

// MeetingStatus reflects the VEVENT STATUS property.
type MeetingStatus int

const (
	StatusConfirmed  MeetingStatus = iota
	StatusTentative
	StatusCancelled
)

// ShowAs reflects TRANSP (and X-MICROSOFT-CDO-BUSYSTATUS when present).
type ShowAs int

const (
	ShowAsBusy    ShowAs = iota
	ShowAsFree    // TRANSP:TRANSPARENT
	ShowAsTentative
	ShowAsOOF
	ShowAsWorkingElsewhere
)

// Meeting is one (possibly expanded) occurrence of a calendar event.
type Meeting struct {
	UID         string
	Summary     string
	Start       time.Time
	End         time.Time
	Location    string
	JoinURL     string   // first URL found in LOCATION or URL property
	Organizer   string
	Status      MeetingStatus
	ShowAs      ShowAs
	IsAllDay    bool
	CalendarIdx int // 0-indexed calendar this was fetched from
	Sequence    int // SEQUENCE value; higher wins on duplicates
}

// Duration returns the meeting length.
func (m Meeting) Duration() time.Duration {
	return m.End.Sub(m.Start)
}
