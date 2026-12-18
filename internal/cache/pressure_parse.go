package cache

import (
	"fmt"
	"strconv"
	"strings"
)

// parsePSI reads Linux pressure stall information for memory.
func parsePSI(text string) (PressureLevel, error) {
	avg := map[string]float64{}
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		for _, f := range fields[1:] {
			if v, ok := strings.CutPrefix(f, "avg10="); ok {
				x, err := strconv.ParseFloat(v, 64)
				if err != nil {
					return PressureCritical, fmt.Errorf("%w: malformed pressure %q", ErrPressureUnavailable, line)
				}
				avg[fields[0]] = x
			}
		}
	}
	some, okSome := avg["some"]
	full, okFull := avg["full"]
	if !okSome || !okFull {
		return PressureCritical, fmt.Errorf("%w: incomplete memory pressure information", ErrPressureUnavailable)
	}
	switch {
	case full >= 10:
		return PressureCritical, nil
	case some >= 10:
		return PressureWarning, nil
	}
	return PressureNormal, nil
}

// parseMeminfo derives a level from MemAvailable as a share of MemTotal.
func parseMeminfo(text string) (PressureLevel, error) {
	values := map[string]float64{}
	for _, line := range strings.Split(text, "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		if v, err := strconv.ParseFloat(fields[0], 64); err == nil {
			values[name] = v
		}
	}
	total, okTotal := values["MemTotal"]
	available, okAvailable := values["MemAvailable"]
	if !okTotal || !okAvailable || total <= 0 || available < 0 {
		return PressureCritical, fmt.Errorf("%w: no MemTotal and MemAvailable", ErrPressureUnavailable)
	}
	switch share := available / total; {
	case share < 0.05:
		return PressureCritical, nil
	case share < 0.15:
		return PressureWarning, nil
	}
	return PressureNormal, nil
}
