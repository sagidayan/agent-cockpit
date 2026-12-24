package main

import (
	"os"
	"slices"
	"strings"
	"time"
)

func main() {
	_ = os.WriteFile(".fakeagent", []byte(strings.Join(append([]string{os.Getenv("COCKPIT_LEAD")}, os.Args[1:]...), "\n")), 0o644)
	if slices.Contains(os.Args, "broken") {
		os.Exit(1)
	}
	time.Sleep(time.Hour)
}
