package tui

import "charm.land/bubbles/v2/key"

type keyMap struct {
	Quit     key.Binding
	Send     key.Binding
	Cancel   key.Binding
	Save     key.Binding
	NextPane key.Binding
	PrevPane key.Binding
	Help     key.Binding
	Orgs     key.Binding
	Projects key.Binding
	Envs     key.Binding
	Scripts  key.Binding
	ToggleLog key.Binding
	SaveLog  key.Binding
	Search   key.Binding
	Filter   key.Binding
	NewReq   key.Binding
	CloneReq key.Binding
	MoveReq  key.Binding
	Rename   key.Binding
	Delete   key.Binding
	Pretty   key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Quit:      key.NewBinding(key.WithKeys("ctrl+q", "ctrl+c"), key.WithHelp("ctrl+q", "quit")),
		Send:      key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("ctrl+r", "send")),
		Cancel:    key.NewBinding(key.WithKeys("ctrl+x"), key.WithHelp("ctrl+x", "cancel")),
		Save:      key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "save")),
		NextPane:  key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next pane")),
		PrevPane:  key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("S-tab", "prev pane")),
		Help:      key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Orgs:      key.NewBinding(key.WithKeys("O"), key.WithHelp("O", "orgs")),
		Projects:  key.NewBinding(key.WithKeys("P"), key.WithHelp("P", "projects")),
		Envs:      key.NewBinding(key.WithKeys("E"), key.WithHelp("E", "envs")),
		Scripts:   key.NewBinding(key.WithKeys("M"), key.WithHelp("M", "middlewares")),
		ToggleLog: key.NewBinding(key.WithKeys("L"), key.WithHelp("L", "auto-log")),
		SaveLog:   key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "save resp")),
		Search:    key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		Filter:    key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "method filter")),
		NewReq:    key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new")),
		CloneReq:  key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "clone")),
		MoveReq:   key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "move")),
		Rename:    key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename")),
		Delete:    key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
		Pretty:    key.NewBinding(key.WithKeys("ctrl+p"), key.WithHelp("ctrl+p", "pretty JSON")),
	}
}
