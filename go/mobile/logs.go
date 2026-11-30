package mobile

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const maxLogLines = 300

type ringLog struct {
	mu    sync.Mutex
	lines []string
}

func newRingLog() *ringLog { return &ringLog{} }

func (l *ringLog) addf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := time.Now().Format("15:04:05") + " " + fmt.Sprintf(format, args...)
	l.lines = append(l.lines, line)
	if len(l.lines) > maxLogLines {
		l.lines = l.lines[len(l.lines)-maxLogLines:]
	}
}

func (l *ringLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}
