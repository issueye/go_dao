// Package fuzzy ranks command-palette style entries for a query.
package fuzzy

import "strings"

// Score ranks one entry: 0 title prefix, 1 title substring,
// 2 subtitle/keyword substring, 3 subsequence, -1 no match.
// Lower is better.
func Score(query, title, subtitle, keywords string) int {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return 0
	}
	titleLower := strings.ToLower(title)
	hay := titleLower + " " + strings.ToLower(subtitle) + " " + keywords
	switch {
	case strings.HasPrefix(titleLower, query):
		return 0
	case strings.Contains(titleLower, query):
		return 1
	case strings.Contains(hay, query):
		return 2
	case Subsequence(query, hay):
		return 3
	}
	return -1
}

func Subsequence(needle, hay string) bool {
	rest := []rune(hay)
	for _, r := range needle {
		found := false
		for len(rest) > 0 {
			if rest[0] == r {
				found = true
				rest = rest[1:]
				break
			}
			rest = rest[1:]
		}
		if !found {
			return false
		}
	}
	return true
}
