package base

import (
	"fmt"
	"strings"
)

func ExtractFromBrackets(s string) string {
	fmt.Printf("ExtractFromBrackets: input=%q\n", s)
	start := strings.Index(s, "<")
	end := strings.LastIndex(s, ">")
	if start >= 0 && end >= 0 && end > start {
		return s[start+1 : end]
	}
	return s
}
