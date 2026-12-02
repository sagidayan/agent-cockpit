package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	systemHeading = "## System"
	promptHeading = "## Prompt"
)

var typeName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func TypesDir() string {
	return filepath.Join(filepath.Dir(Path()), "types")
}

func TypePath(name string) string {
	return filepath.Join(TypesDir(), name+".md")
}

func LoadTypes() []Mode {
	files, _ := filepath.Glob(filepath.Join(TypesDir(), "*.md"))
	slices.Sort(files)
	var types []Mode
	for _, f := range files {
		data, err := os.ReadFile(f)
		name := strings.TrimSuffix(filepath.Base(f), ".md")
		if err == nil && typeName.MatchString(name) {
			types = append(types, ParseType(name, string(data)))
		}
	}
	return types
}

func ParseType(name, data string) Mode {
	m := Mode{Name: name}
	body := data
	if rest, ok := strings.CutPrefix(data, "---\n"); ok {
		if head, tail, ok := strings.Cut(rest, "\n---\n"); ok {
			m, body = header(m, head), tail
		}
	}
	m.System, m.Prompt = sections(body)
	return m
}

func header(m Mode, head string) Mode {
	for line := range strings.SplitSeq(head, "\n") {
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "title":
			m.Title = value
		case "description":
			m.Description = value
		case "input":
			m.Input = value
		case "agent":
			m.Agent = value
		case "lead":
			if lead, err := strconv.ParseBool(value); err == nil {
				m.Lead = &lead
			}
		}
	}
	return m
}

func sections(body string) (system, prompt string) {
	parts := map[string][]string{}
	section := ""
	for line := range strings.SplitSeq(body, "\n") {
		switch strings.TrimSpace(line) {
		case systemHeading, promptHeading:
			section = strings.TrimSpace(line)
		default:
			parts[section] = append(parts[section], line)
		}
	}
	text := func(heading string) string { return strings.TrimSpace(strings.Join(parts[heading], "\n")) }
	if section == "" {
		return "", text("")
	}
	return text(systemHeading), text(promptHeading)
}

func FormatType(m Mode) string {
	var b strings.Builder
	b.WriteString("---\n")
	for _, kv := range [][2]string{{"title", m.Title}, {"description", m.Description}, {"input", m.Input}, {"agent", m.Agent}} {
		if kv[1] != "" {
			fmt.Fprintf(&b, "%s: %s\n", kv[0], kv[1])
		}
	}
	if m.Lead != nil {
		fmt.Fprintf(&b, "lead: %t\n", *m.Lead)
	}
	fmt.Fprintf(&b, "---\n\n%s\n\n%s\n\n%s\n\n%s\n", systemHeading, m.System, promptHeading, m.Prompt)
	return b.String()
}

func SaveType(m Mode) error {
	if !typeName.MatchString(m.Name) {
		return fmt.Errorf("type name %q: use lowercase letters, digits and dashes", m.Name)
	}
	if err := os.MkdirAll(TypesDir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(TypePath(m.Name), []byte(FormatType(m)), 0o644)
}

func RemoveType(name string) error {
	if !typeName.MatchString(name) {
		return fmt.Errorf("no custom type named %q", name)
	}
	err := os.Remove(TypePath(name))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no custom type named %q", name)
	}
	return err
}

func TypeName(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}
