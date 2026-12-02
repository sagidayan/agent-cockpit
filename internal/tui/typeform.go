package tui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/modes"
	"github.com/sagidayan/agent-cockpit/internal/paths"
)

type typeStep int

const (
	typeAbout typeStep = iota
	typeInput
	typeAgent
	typeLead
	typeSystem
	typePrompt
)

var typeInputs = []suggestion{
	{"project folder", "works in a project or any folder", modes.InputDir},
	{"ticket", "starts from a ticket key or URL, then a folder", modes.InputTicket},
	{"pull request", "starts from a PR URL, in its own folder", modes.InputURL},
	{"home folder", "needs no folder", modes.InputNone},
	{"disposable folder", "a fresh chat folder that kill deletes", modes.InputTemp},
}

var typeAgents = []suggestion{
	{"any", "pick one when starting", ""},
	{"claude", "", "claude"},
	{"codex", "", "codex"},
	{"opencode", "", "opencode"},
}

var typeLeads = []suggestion{
	{"no", "makes the changes itself", ""},
	{"yes", "plans with you and delegates the work to child agents", ""},
}

type typeForm struct {
	name        string
	title       textinput.Model
	description textinput.Model
	onDesc      bool
	input       int
	agent       int
	lead        bool
	system      textarea.Model
	prompt      textarea.Model
	step        typeStep
	err         string
}

func newTypeForm(m config.Mode, width int) typeForm {
	f := typeForm{
		name: m.Name, title: newField(width), description: newField(width),
		system: newArea(width, "Standing instructions: role, rules, style. Optional."),
		prompt: newArea(width, "The first message. Use {{.Task}}, {{.Ticket}}, {{.URL}}, {{.Dir}} or {{.Project}}. Optional."),
		input:  max(0, slices.IndexFunc(typeInputs, func(s suggestion) bool { return s.value == cmp.Or(m.Input, modes.InputDir) })),
		agent:  max(0, slices.IndexFunc(typeAgents, func(s suggestion) bool { return s.value == m.Agent })),
		lead:   modes.IsLead(m),
	}
	f.title.Placeholder = "e.g. Security review"
	f.description.Placeholder = "shown next to it in the new-session wizard"
	f.title.SetValue(m.Title)
	f.description.SetValue(m.Description)
	f.system.SetValue(m.System)
	f.prompt.SetValue(m.Prompt)
	return f
}

func newArea(width int, placeholder string) textarea.Model {
	ta := textarea.New()
	ta.Prompt = "  "
	ta.ShowLineNumbers = false
	ta.Placeholder = placeholder
	ta.SetWidth(max(width-6, 20))
	ta.SetHeight(6)
	s := textarea.DefaultDarkStyles()
	s.Focused.Placeholder = mutedStyle
	s.Blurred.Placeholder = mutedStyle
	s.Cursor.Color = accent
	ta.SetStyles(s)
	return ta
}

func (f typeForm) editing() bool {
	return f.name != ""
}

func (f typeForm) canLead() bool {
	in := typeInputs[f.input].value
	return in == modes.InputDir || in == modes.InputTicket
}

func (f typeForm) steps() []typeStep {
	steps := []typeStep{typeAbout, typeInput, typeAgent}
	if f.canLead() {
		steps = append(steps, typeLead)
	}
	return append(steps, typeSystem, typePrompt)
}

func (f typeForm) first() bool {
	return f.step == typeAbout
}

func (f typeForm) last() bool {
	return f.step == typePrompt
}

func (f typeForm) textStep() bool {
	return f.step == typeSystem || f.step == typePrompt
}

func (f typeForm) next() (typeForm, tea.Cmd) {
	f.err = ""
	if f.step == typeAbout && config.TypeName(f.title.Value()) == "" {
		f.err = "give it a name with letters or digits"
		return f, nil
	}
	steps := f.steps()
	return f.enter(steps[min(slices.Index(steps, f.step)+1, len(steps)-1)])
}

func (f typeForm) back() (typeForm, tea.Cmd) {
	f.err = ""
	steps := f.steps()
	return f.enter(steps[max(slices.Index(steps, f.step)-1, 0)])
}

func (f typeForm) enter(step typeStep) (typeForm, tea.Cmd) {
	f.step = step
	f.title.Blur()
	f.description.Blur()
	f.system.Blur()
	f.prompt.Blur()
	switch step {
	case typeAbout:
		if f.onDesc {
			return f, f.description.Focus()
		}
		return f, f.title.Focus()
	case typeSystem:
		return f, f.system.Focus()
	case typePrompt:
		return f, f.prompt.Focus()
	}
	return f, nil
}

func (f typeForm) update(msg tea.KeyPressMsg) (typeForm, tea.Cmd) {
	f.err = ""
	key := msg.String()
	switch f.step {
	case typeAbout:
		if key == "tab" || key == "shift+tab" || key == "up" || key == "down" {
			f.onDesc = !f.onDesc
			return f.enter(typeAbout)
		}
	case typeInput:
		f.input, _ = move(f.input, len(typeInputs), key)
		return f, nil
	case typeAgent:
		f.agent, _ = move(f.agent, len(typeAgents), key)
		return f, nil
	case typeLead:
		if _, ok := move(0, 2, key); ok {
			f.lead = !f.lead
		}
		return f, nil
	}
	return f.updateInput(msg)
}

func (f typeForm) updateInput(msg tea.Msg) (typeForm, tea.Cmd) {
	var cmd tea.Cmd
	switch f.step {
	case typeAbout:
		if f.onDesc {
			f.description, cmd = f.description.Update(msg)
		} else {
			f.title, cmd = f.title.Update(msg)
		}
	case typeSystem:
		f.system, cmd = f.system.Update(msg)
	case typePrompt:
		f.prompt, cmd = f.prompt.Update(msg)
	}
	return f, cmd
}

func (f typeForm) mode() config.Mode {
	m := config.Mode{
		Name:        cmp.Or(f.name, config.TypeName(f.title.Value())),
		Title:       strings.TrimSpace(f.title.Value()),
		Description: strings.TrimSpace(f.description.Value()),
		Input:       typeInputs[f.input].value,
		Agent:       typeAgents[f.agent].value,
		System:      strings.TrimSpace(f.system.Value()),
		Prompt:      strings.TrimSpace(f.prompt.Value()),
	}
	if f.canLead() {
		lead := f.lead
		m.Lead = &lead
	}
	return m
}

func (m model) openTypeForm(name string) (model, tea.Cmd) {
	cfg, _ := config.Load()
	all := modes.All(cfg.Modes)
	t := config.Mode{}
	if name != "" {
		found, ok := modes.Find(all, name)
		if !ok {
			m.actionErr = fmt.Errorf("no type named %q", name)
			return m, nil
		}
		t = found
	}
	m.typing, m.types = true, newTypeForm(t, m.width)
	var cmd tea.Cmd
	m.types, cmd = m.types.enter(typeAbout)
	return m, cmd
}

func (m model) updateTypeForm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch key := msg.String(); {
	case key == "ctrl+c":
		return m, tea.Quit
	case key == "esc" && m.types.first():
		m.typing = false
		return m, nil
	case key == "esc":
		m.types, cmd = m.types.back()
		return m, cmd
	case key == "tab" && m.types.last():
		return m.saveType()
	case key == "enter" && !m.types.textStep(), key == "tab" && m.types.textStep():
		m.types, cmd = m.types.next()
		return m, cmd
	}
	m.types, cmd = m.types.update(msg)
	return m, cmd
}

func (m model) saveType() (tea.Model, tea.Cmd) {
	t := m.types.mode()
	cfg, _ := config.Load()
	if _, taken := modes.Find(modes.All(cfg.Modes), t.Name); taken && !m.types.editing() {
		m.types.err = fmt.Sprintf("a type named %q already exists, use :type edit %s", t.Name, t.Name)
		return m, nil
	}
	if err := config.SaveType(t); err != nil {
		m.types.err = err.Error()
		return m, nil
	}
	m.typing = false
	m.notice = "✓ saved type " + t.Title + " · " + paths.Contract(config.TypePath(t.Name))
	return m, nil
}

func cmdType(m model, args string) (model, tea.Cmd) {
	fields := strings.Fields(args)
	switch {
	case len(fields) == 0 || fields[0] == "new" && len(fields) == 1:
		return m.openTypeForm("")
	case fields[0] == "edit" && len(fields) == 2:
		return m.openTypeForm(fields[1])
	case fields[0] == "rm" && len(fields) == 2:
		name := fields[1]
		m.confirm = &confirmation{
			prompt: "delete type " + name + "? (y/N)",
			run: func(m model) (model, tea.Cmd) {
				if m.actionErr = config.RemoveType(name); m.actionErr == nil {
					m.notice = "✓ deleted type " + name
				}
				return m, nil
			},
		}
		return m, nil
	}
	m.actionErr = errors.New("usage: :type [new | edit <name> | rm <name>]")
	return m, nil
}

func (m model) typeView() string {
	f := m.types
	steps := f.steps()
	i := slices.Index(steps, f.step)
	title := "new session type"
	if f.editing() {
		title = "edit type " + f.name
	}
	head := spread(keyStyle.Render(withIcon(icons.plus, title)), subtleStyle.Render(fmt.Sprintf("step %d of %d", i+1, len(steps))), m.width-2)
	rows := []string{strings.TrimPrefix(head, " "), "", nameStyle.Render(typeQuestions[f.step])}
	if hint := typeHints[f.step]; hint != "" {
		rows = append(rows, mutedStyle.Render(hint))
	}
	rows = append(rows, m.typeBody()...)
	if f.err != "" {
		rows = append(rows, errStyle.Render(f.err))
	}
	return boxStyle.Width(max(m.width, 10)).Render(strings.Join(rows, "\n"))
}

var typeQuestions = map[typeStep]string{
	typeAbout:  "What's it called?",
	typeInput:  "What does it start from?",
	typeAgent:  "Which agent?",
	typeLead:   "Should it lead?",
	typeSystem: "Standing instructions (system prompt)",
	typePrompt: "First message",
}

var typeHints = map[typeStep]string{
	typeSystem: "Kept for the whole session. Cockpit puts its lead instructions before it when the type leads.",
	typePrompt: "Cockpit puts the ticket or PR instructions before it, and adds the task you type when starting unless you use {{.Task}}.",
}

func (m model) typeBody() []string {
	f := m.types
	switch f.step {
	case typeAbout:
		return []string{m.formRow("name", f.title.View(), !f.onDesc), m.formRow("about", f.description.View(), f.onDesc)}
	case typeInput:
		return m.choices(typeInputs, f.input)
	case typeAgent:
		return m.choices(typeAgents, f.agent)
	case typeLead:
		if f.lead {
			return m.choices(typeLeads, 1)
		}
		return m.choices(typeLeads, 0)
	case typeSystem:
		return []string{f.system.View()}
	}
	return []string{f.prompt.View()}
}

var typeKeys = map[typeStep][][2]string{
	typeAbout:  {{"tab", "name / about"}, {"⏎", "next"}, {"esc", "cancel"}},
	typeInput:  {{"↑↓", "choose"}, {"⏎", "next"}, {"esc", "back"}},
	typeAgent:  {{"↑↓", "choose"}, {"⏎", "next"}, {"esc", "back"}},
	typeLead:   {{"↑↓", "choose"}, {"⏎", "next"}, {"esc", "back"}},
	typeSystem: {{"⏎", "newline"}, {"tab", "next"}, {"esc", "back"}},
	typePrompt: {{"⏎", "newline"}, {"tab", "save"}, {"esc", "back"}},
}
