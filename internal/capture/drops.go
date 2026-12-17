package capture

import (
	"regexp"
	"strconv"
)

var dropsPattern = regexp.MustCompile(`(\d+)\s+packets?\s+dropped\s+by\s+kernel`)

// ParseDrops extracts the kernel drop count from a tcpdump summary line.
func ParseDrops(line string) int {
	m := dropsPattern.FindStringSubmatch(line)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0
	}
	return n
}
