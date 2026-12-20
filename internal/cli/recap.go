package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/recap"
)

type briefed struct {
	recap.Briefing
	err error
}

func recapCmd(args []string) error {
	if len(args) > 0 {
		return errUsage
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	items, err := recap.Load(time.Now())
	if err != nil {
		return err
	}
	printRecap(os.Stdout, items, brief(items, cfg.Recap), time.Now())
	return nil
}

func brief(items []recap.Item, cfg config.Recap) []briefed {
	out := make([]briefed, len(items))
	var wg sync.WaitGroup
	for i, it := range items {
		wg.Go(func() {
			b := recap.Gather(it)
			var err error
			if cfg.Summarize && b.Summary == "" && b.Material() {
				b, err = recap.Summarize(context.Background(), it, b, cfg.Model)
			}
			out[i] = briefed{b, err}
		})
	}
	wg.Wait()
	return out
}

func printRecap(w io.Writer, items []recap.Item, briefs []briefed, now time.Time) {
	if len(items) == 0 {
		fmt.Fprintln(w, "Nothing to recap: no agents running and nothing closed lately.")
		return
	}
	section := recap.Section(-1)
	for i, it := range items {
		if it.Section != section {
			if section >= 0 {
				fmt.Fprintln(w)
			}
			section = it.Section
			fmt.Fprintln(w, strings.ToUpper(recap.Titles[section]))
		}
		fmt.Fprintf(w, "  %s  %s\n", it.Name, strings.Join(meta(it, now), " · "))
		for _, line := range details(it, briefs[i]) {
			if line[1] != "" {
				fmt.Fprintf(w, "    %-12s%s\n", line[0], line[1])
			}
		}
	}
}

func details(it recap.Item, b briefed) [][2]string {
	var lines [][2]string
	if b.HasPlace {
		lines = append(lines, [2]string{"git", recap.PlaceText(b.Place)})
	}
	if b.Summary != "" {
		for _, s := range recap.Sections(b.Summary) {
			lines = append(lines, [2]string{strings.ToLower(s[0]), s[1]})
		}
	} else {
		lines = append(lines, [2]string{"asked", it.Asked}, [2]string{"said", it.Said})
	}
	if b.err != nil {
		lines = append(lines, [2]string{"no brief", b.err.Error()})
	}
	return append(lines, [2]string{"diff", it.Changes})
}

func meta(it recap.Item, now time.Time) []string {
	parts := []string{it.Project, it.Kind}
	if it.Lead {
		parts = append(parts, "lead")
	}
	if it.Parent != "" {
		parts = append(parts, "child of "+it.Parent)
	}
	if it.Status != "" {
		parts = append(parts, strings.ReplaceAll(string(it.Status), "_", " "))
	}
	verb := "updated "
	if it.Section == recap.Closed {
		verb = "closed "
	}
	if !it.When.IsZero() {
		parts = append(parts, verb+recap.Age(now.Sub(it.When))+" ago")
	}
	return parts
}
