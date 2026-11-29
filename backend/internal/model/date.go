package model

import (
	"fmt"
	"time"
)

// istOffsetSeconds is India Standard Time, UTC+5:30. India has no daylight
// saving, and the Alpine image has no tzdata, so a fixed zone is used.
const istOffsetSeconds = 5*60*60 + 30*60

// ShopZone is the time zone every shop runs in.
var ShopZone = time.FixedZone("IST", istOffsetSeconds)

// dateLayout is how a Date is written: YYYY-MM-DD.
const dateLayout = "2006-01-02"

// hoursPerDay converts durations to whole days.
const hoursPerDay = 24

// Date is a calendar day in the shop's zone, as YYYY-MM-DD. The empty Date
// means "none". Dates compare correctly as strings.
type Date string

// Today returns the shop's calendar day at t.
func Today(t time.Time) Date { return Date(t.In(ShopZone).Format(dateLayout)) }

// ParseDate validates a YYYY-MM-DD string.
func ParseDate(s string) (Date, error) {
	if _, err := time.ParseInLocation(dateLayout, s, ShopZone); err != nil {
		return "", fmt.Errorf("bad date %q", s)
	}
	return Date(s), nil
}

// Time is midnight at the start of d in the shop's zone.
func (d Date) Time() time.Time {
	t, _ := time.ParseInLocation(dateLayout, string(d), ShopZone)
	return t
}

// AddDays returns d moved by n days.
func (d Date) AddDays(n int) Date { return Date(d.Time().AddDate(0, 0, n).Format(dateLayout)) }

// DaysUntil returns how many days from d to other; negative if other is earlier.
func (d Date) DaysUntil(other Date) int {
	return int(other.Time().Sub(d.Time()).Hours() / hoursPerDay)
}
