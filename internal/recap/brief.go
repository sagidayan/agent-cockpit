package recap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sagidayan/agent-cockpit/internal/gitdiff"
	"github.com/sagidayan/agent-cockpit/internal/state"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
	"github.com/sagidayan/agent-cockpit/internal/transcript"
)

const (
	recentMessages = 40
	messageChars   = 1500
	goalChars      = 3000
	paneLines      = 200
	summaryTimeout = 2 * time.Minute
)

type Briefing struct {
	Place    gitdiff.Place
	HasPlace bool
	Goal     string
	Recent   []transcript.Message
	Screen   string
	Stamp    string
	Summary  string
	CostUSD  float64
}

func (b Briefing) Material() bool {
	return len(b.Recent) > 0 || b.Screen != ""
}

type cached struct {
	Stamp   string  `json:"stamp"`
	Summary string  `json:"summary"`
	CostUSD float64 `json:"cost_usd"`
}

var slots = make(chan struct{}, 3)

func Gather(it Item) Briefing {
	var b Briefing
	b.Place, b.HasPlace = gitdiff.Position(it.Dir)
	if info, err := os.Stat(it.Transcript); err == nil {
		b.Goal = transcript.Goal(it.Transcript)
		b.Recent, _ = transcript.Conversation(it.Transcript, recentMessages)
		b.Stamp = fmt.Sprintf("%d-%d", info.Size(), info.ModTime().Unix())
	} else if it.Pane != "" {
		b.Screen, _ = tmux.Capture(it.Pane, paneLines)
		h := fnv.New64a()
		h.Write([]byte(b.Screen))
		b.Stamp = fmt.Sprintf("%x", h.Sum64())
	}
	var c cached
	if readCache(it.Key, &c) && c.Stamp == b.Stamp && b.Stamp != "" {
		b.Summary, b.CostUSD = c.Summary, c.CostUSD
	}
	return b
}

func Summarize(ctx context.Context, it Item, b Briefing, model string) (Briefing, error) {
	slots <- struct{}{}
	defer func() { <-slots }()
	ctx, cancel := context.WithTimeout(ctx, summaryTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", "-p", "--model", model, "--output-format", "json",
		"--no-session-persistence", "--tools", "", "--strict-mcp-config", "--setting-sources", "", "--disable-slash-commands",
		"--system-prompt", "You write short, plain summaries of coding agent sessions.")
	cmd.Dir = os.TempDir()
	cmd.Env = withoutTmux(os.Environ())
	cmd.Stdin = strings.NewReader(prompt(it, b))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return b, fmt.Errorf("claude -p: %w %s", err, strings.TrimSpace(stderr.String()))
	}
	var res struct {
		Result  string  `json:"result"`
		IsError bool    `json:"is_error"`
		CostUSD float64 `json:"total_cost_usd"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return b, fmt.Errorf("claude -p: %w", err)
	}
	if res.IsError {
		return b, errors.New("claude -p: " + strings.TrimSpace(res.Result))
	}
	b.Summary, b.CostUSD = strings.TrimSpace(res.Result), res.CostUSD
	return b, writeCache(it.Key, cached{b.Stamp, b.Summary, b.CostUSD})
}

func withoutTmux(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == "TMUX" || name == "TMUX_PANE" || name == "COCKPIT_LEAD"
	})
}

const instructions = `Summarize this coding agent session for the person who owns it, so they can pick it up quickly, for example at the start of the day.
Reply with exactly these four lines and nothing else. Each is one to three short sentences in simple English, without markdown:
Goal: what the session is trying to achieve.
Done: what is already done.
Where it is: where it stopped, and whether it is waiting for the user.
Next: the next steps.
Only use what the material below says. Write "unclear" when it does not say.`

func prompt(it Item, b Briefing) string {
	var s strings.Builder
	s.WriteString(instructions + "\n\n")
	fmt.Fprintf(&s, "Session: %s, a %s agent in %s, status %s.\n", it.Name, it.Kind, it.Project, statusText(it))
	if b.HasPlace {
		fmt.Fprintf(&s, "Git: %s.\n", PlaceText(b.Place))
	}
	if it.Changes != "" {
		fmt.Fprintf(&s, "Changes: %s.\n", it.Changes)
	}
	if b.Goal != "" {
		fmt.Fprintf(&s, "\nFirst task:\n%s\n", clip(b.Goal, goalChars))
	}
	if len(b.Recent) > 0 {
		s.WriteString("\nRecent conversation, oldest first:\n")
		for _, m := range b.Recent {
			fmt.Fprintf(&s, "%s: %s\n", m.Role, clip(m.Text, messageChars))
		}
	}
	if b.Screen != "" {
		fmt.Fprintf(&s, "\nIts terminal, last %d lines:\n%s\n", paneLines, b.Screen)
	}
	return s.String()
}

func statusText(it Item) string {
	if it.Section == Closed {
		return "closed"
	}
	return strings.ReplaceAll(string(it.Status), "_", " ")
}

func PlaceText(p gitdiff.Place) string {
	parts := []string{"branch " + p.Branch}
	if p.Base != "" {
		parts = append(parts, plural(p.Ahead, "commit")+" ahead of "+p.Base)
	}
	parts = append(parts, plural(p.Uncommitted, "uncommitted file"))
	return strings.Join(parts, ", ")
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

var label = regexp.MustCompile(`^\**(Goal|Done|Where it is|Next)\**:\**\s*`)

func Sections(summary string) [][2]string {
	var out [][2]string
	for line := range strings.SplitSeq(summary, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if m := label.FindStringSubmatch(line); m != nil {
			out = append(out, [2]string{m[1], strings.TrimSpace(line[len(m[0]):])})
			continue
		}
		if len(out) == 0 {
			out = append(out, [2]string{"", line})
			continue
		}
		out[len(out)-1][1] += " " + line
	}
	return out
}

func cachePath(key string) string {
	h := fnv.New64a()
	h.Write([]byte(key))
	return filepath.Join(state.RecapDir(), fmt.Sprintf("%x.json", h.Sum64()))
}

func readCache(key string, c *cached) bool {
	data, err := os.ReadFile(cachePath(key))
	return err == nil && json.Unmarshal(data, c) == nil
}

func writeCache(key string, c cached) error {
	path := cachePath(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
