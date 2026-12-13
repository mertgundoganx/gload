package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mertgundoganx/gload/v2/internal/metrics"
	"github.com/mertgundoganx/gload/v2/internal/runner"
	"github.com/mertgundoganx/gload/v2/pkg/config"
)

type tickMsg time.Time
type doneMsg struct{}

type model struct {
	cfg      *config.Config
	runner   *runner.Runner
	snapshot metrics.Snapshot
	done     bool
	cancel   context.CancelFunc
}

func NewModel(cfg *config.Config, r *runner.Runner, cancel context.CancelFunc) model {
	return model{
		cfg:    cfg,
		runner: r,
		cancel: cancel,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tickCmd(), waitForDone(m.runner))
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			m.cancel()
			return m, tea.Quit
		}

	case tickMsg:
		if m.done {
			return m, nil // final results are frozen; stop polling
		}
		m.snapshot = m.runner.Metrics.Snapshot()
		return m, tickCmd()

	case doneMsg:
		m.snapshot = m.runner.Metrics.Snapshot()
		m.done = true
		return m, nil
	}

	return m, nil
}

func (m model) View() tea.View {
	v := tea.NewView(renderView(m))
	v.AltScreen = true
	return v
}

func tickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func waitForDone(r *runner.Runner) tea.Cmd {
	return func() tea.Msg {
		<-r.Done
		return doneMsg{}
	}
}
