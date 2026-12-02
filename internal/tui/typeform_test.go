package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/modes"
)

func TestTypeFormSteps(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		input string
		want  []typeStep
	}{
		{name: "folder types can lead", input: modes.InputDir, want: []typeStep{typeAbout, typeInput, typeAgent, typeLead, typeSystem, typePrompt}},
		{name: "ticket types can lead", input: modes.InputTicket, want: []typeStep{typeAbout, typeInput, typeAgent, typeLead, typeSystem, typePrompt}},
		{name: "review types can't", input: modes.InputURL, want: []typeStep{typeAbout, typeInput, typeAgent, typeSystem, typePrompt}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, newTypeForm(config.Mode{Input: tc.input}, 80).steps())
		})
	}
}

func TestTypeWizard(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	press := func(m model, keys ...tea.KeyPressMsg) model {
		for _, k := range keys {
			next, _ := m.updateTypeForm(k)
			m = next.(model)
		}
		return m
	}
	typed := func(s string) []tea.KeyPressMsg {
		var keys []tea.KeyPressMsg
		for _, r := range s {
			keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		return keys
	}
	enter, tab, down, esc := tea.KeyPressMsg{Code: tea.KeyEnter}, tea.KeyPressMsg{Code: tea.KeyTab}, tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeyEscape}

	m, _ := model{}.openTypeForm("")
	m = press(m, enter)
	require.Equal(t, typeAbout, m.types.step)
	require.NotEmpty(t, m.types.err)

	m = press(m, typed("SRE triage")...)
	m = press(m, tab)
	m = press(m, typed("pages from alerts")...)
	m = press(m, enter, down, enter, down, enter, down, enter)
	require.Equal(t, typeSystem, m.types.step)
	m = press(m, typed("Be careful.")...)
	m = press(m, enter)
	m = press(m, typed("Ask first.")...)
	m = press(m, tab)
	m = press(m, typed("Look at {{.Ticket}}")...)
	m = press(m, tab)
	require.False(t, m.typing)
	require.Contains(t, m.notice, "saved type SRE triage")

	cfg, err := config.Load()
	require.NoError(t, err)
	got, ok := modes.Find(modes.All(cfg.Modes), "sre-triage")
	require.True(t, ok)
	lead := true
	require.Equal(t, config.Mode{
		Name: "sre-triage", Title: "SRE triage", Description: "pages from alerts", Input: modes.InputTicket,
		Agent: "claude", Lead: &lead, System: "Be careful.\nAsk first.", Prompt: "Look at {{.Ticket}}",
	}, got)

	m, _ = model{}.openTypeForm("")
	m.types.title.SetValue("SRE triage")
	saved, _ := m.saveType()
	require.Contains(t, saved.(model).types.err, "already exists")

	m, _ = model{}.openTypeForm("sre-triage")
	require.Equal(t, "SRE triage", m.types.title.Value())
	m = press(m, esc)
	require.False(t, m.typing)

	m, _ = cmdType(m, "rm sre-triage")
	m, _ = m.confirm.run(m)
	require.NoError(t, m.actionErr)
	require.NoFileExists(t, config.TypePath("sre-triage"))
}
