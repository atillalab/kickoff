package calendar

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ParseSelection parses comma-separated numbers and inclusive ranges.
func ParseSelection(input string, max int) ([]int, error) {
	seen := map[int]bool{}
	for _, part := range strings.Split(strings.TrimSpace(input), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty selection")
		}
		bounds := strings.Split(part, "-")
		if len(bounds) > 2 {
			return nil, fmt.Errorf("invalid selection %q", part)
		}
		first, err := strconv.Atoi(strings.TrimSpace(bounds[0]))
		if err != nil {
			return nil, fmt.Errorf("invalid selection %q", part)
		}
		last := first
		if len(bounds) == 2 {
			last, err = strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err != nil || last < first {
				return nil, fmt.Errorf("invalid range %q", part)
			}
		}
		if first < 1 || last > max {
			return nil, fmt.Errorf("selection must be between 1 and %d", max)
		}
		for n := first; n <= last; n++ {
			seen[n] = true
		}
	}
	result := make([]int, 0, len(seen))
	for n := range seen {
		result = append(result, n)
	}
	sort.Ints(result)
	if len(result) == 0 {
		return nil, fmt.Errorf("select at least one match")
	}
	return result, nil
}
