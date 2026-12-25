package main

import (
	"fmt"
	"time"

	"github.com/ryotapoi/somniloq/internal/core"
)

func buildSessionFilter(now time.Time, since, until string) (core.SessionFilter, error) {
	var filter core.SessionFilter
	var err error
	if since != "" {
		filter.Since, err = resolveTimeFlag(since, now, false, time.Local)
		if err != nil {
			return filter, err
		}
	}
	if until != "" {
		filter.Until, err = resolveTimeFlag(until, now, true, time.Local)
		if err != nil {
			return filter, err
		}
	}
	return filter, checkFilterRange(filter)
}

func checkFilterRange(filter core.SessionFilter) error {
	if filter.Since == "" || filter.Until == "" {
		return nil
	}
	since, _ := time.Parse(time.RFC3339Nano, filter.Since)
	until, _ := time.Parse(time.RFC3339Nano, filter.Until)
	if !since.Before(until) {
		return fmt.Errorf("--since must be before --until")
	}
	return nil
}

func resolveTimeFlag(value string, now time.Time, isUntil bool, loc *time.Location) (string, error) {
	t, dateOnly, err := core.ParseTimeRef(value, now, loc)
	if err != nil {
		return "", err
	}
	if dateOnly {
		t, err = parseShowTime(value, isUntil, dayBoundary{}, loc)
		if err != nil {
			return "", err
		}
	}
	return formatFilterTime(value, t)
}

func formatFilterTime(value string, resolved time.Time) (string, error) {
	encoded, err := resolved.UTC().MarshalText()
	if err != nil {
		return "", fmt.Errorf("invalid time %q: UTC year must be 0000-9999", value)
	}
	return string(encoded), nil
}

func (boundary dayBoundary) onDate(date time.Time, dayOffset int, loc *time.Location) time.Time {
	year, month, day := date.Date()
	hour := int(boundary.offset / time.Hour)
	minute := int(boundary.offset % time.Hour / time.Minute)
	return time.Date(year, month, day+dayOffset, hour, minute, 0, 0, loc)
}
