package app

// Key binding definitions for navitui.
// Maps action IDs to their default keys, matching the original Python keybinds.

import (
	"github.com/charmbracelet/bubbles/key"
)

// KeyMap holds all key bindings used in the app.
type keyMap struct {
	PlayPause     key.Binding
	NextTrack     key.Binding
	PrevTrack     key.Binding
	Shuffle       key.Binding
	Repeat        key.Binding
	SeekBack      key.Binding
	SeekForward   key.Binding
	SeekBackBig   key.Binding
	SeekForwardBig key.Binding
	VolumeDown    key.Binding
	VolumeUp      key.Binding
	Mute          key.Binding
	Speed         key.Binding
	SleepTimer    key.Binding
	Enqueue       key.Binding
	PlayNext      key.Binding
	QueueRemove   key.Binding
	QueueClear    key.Binding
	QueueMoveUp   key.Binding
	QueueMoveDown key.Binding
	QueueSave     key.Binding
	PanelPrev     key.Binding
	PanelNext     key.Binding
	GoTop         key.Binding
	GoBottom      key.Binding
	Home          key.Binding
	End           key.Binding

	Zen           key.Binding
	AudioDevice   key.Binding
	ServerSwitch  key.Binding
	Help          key.Binding
	Quit          key.Binding
	Filter        key.Binding
	Enter         key.Binding
	Up            key.Binding
	Down          key.Binding
	Escape        key.Binding
}

// ShortHelp returns key bindings to be shown in the help menu.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{
		k.PlayPause, k.NextTrack, k.Shuffle, k.Repeat,
		k.Zen, k.Help, k.Quit,
	}
}

// FullHelp returns all key bindings.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.PlayPause, k.NextTrack, k.PrevTrack, k.Shuffle, k.Repeat},
		{k.SeekBack, k.SeekForward, k.VolumeDown, k.VolumeUp, k.Mute},
		{k.Speed, k.SleepTimer, k.Enqueue, k.PlayNext, k.QueueRemove},
		{k.QueueClear, k.PanelPrev, k.PanelNext},
		{k.GoTop, k.GoBottom, k.Home, k.End},
		{k.Zen, k.AudioDevice, k.ServerSwitch},
		{k.Filter, k.Help, k.Quit},
	}
}

// defaultKeys creates a keyMap with the default keybindings from the Python version.
func defaultKeys() keyMap {
	return keyMap{
		PlayPause:       key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "play/pause")),
		NextTrack:       key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "next")),
		PrevTrack:       key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "prev")),
		Shuffle:         key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "shuffle")),
		Repeat:          key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "repeat")),
		SeekBack:        key.NewBinding(key.WithKeys("left"), key.WithHelp("←", "seek -5s")),
		SeekForward:     key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "seek +5s")),
		SeekBackBig:     key.NewBinding(key.WithKeys("shift+left"), key.WithHelp("S-←", "seek -30s")),
		SeekForwardBig:  key.NewBinding(key.WithKeys("shift+right"), key.WithHelp("S-→", "seek +30s")),
		VolumeDown:      key.NewBinding(key.WithKeys("-", "_", "shift+minus"), key.WithHelp("-/_", "volume down")),
		VolumeUp:        key.NewBinding(key.WithKeys("+", "=", "shift+equal"), key.WithHelp("+/=", "volume up")),
		Mute:            key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "mute")),
		Speed:           key.NewBinding(key.WithKeys(">", "."), key.WithHelp(">", "speed")),
		SleepTimer:      key.NewBinding(key.WithKeys("<", ","), key.WithHelp("<", "sleep timer")),
		Enqueue:         key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "enqueue")),
		PlayNext:        key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "play next")),
		QueueRemove:     key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "queue remove")),
		QueueClear:      key.NewBinding(key.WithKeys("X"), key.WithHelp("X", "clear queue")),
		QueueMoveUp:     key.NewBinding(key.WithKeys("ctrl+up"), key.WithHelp("C-↑", "queue up")),
		QueueMoveDown:   key.NewBinding(key.WithKeys("ctrl+down"), key.WithHelp("C-↓", "queue down")),
		QueueSave:       key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("C-s", "save queue")),
		PanelPrev:       key.NewBinding(key.WithKeys("h", "shift+tab"), key.WithHelp("h/S-tab", "panel prev")),
		PanelNext:       key.NewBinding(key.WithKeys("l", "tab"), key.WithHelp("l/tab", "panel next")),
		GoTop:           key.NewBinding(key.WithKeys("g"), key.WithHelp("gg", "go top")),
		GoBottom:        key.NewBinding(key.WithKeys("G"), key.WithHelp("G", "go bottom")),
		Home:            key.NewBinding(key.WithKeys("home"), key.WithHelp("Home", "go top")),
		End:             key.NewBinding(key.WithKeys("end"), key.WithHelp("End", "go bottom")),

		Zen:             key.NewBinding(key.WithKeys("z"), key.WithHelp("z", "zen")),
		AudioDevice:     key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("C-o", "audio device")),
		ServerSwitch:    key.NewBinding(key.WithKeys("ctrl+g"), key.WithHelp("C-g", "server switch")),
		Help:            key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:            key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Filter:          key.NewBinding(key.WithKeys("\\"), key.WithHelp("\\", "filter")),
		Enter:           key.NewBinding(key.WithKeys("enter")),
		Up:              key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:            key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Escape:          key.NewBinding(key.WithKeys("esc")),
	}
}
