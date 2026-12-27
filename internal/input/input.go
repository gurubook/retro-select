// Package input defines the navigation actions the UI understands,
// independent of the physical input device (keyboard, D-pad, touch),
// plus the typed characters the list search consumes.
package input

import "fmt"

// Action is a single navigation intent.
type Action int

const (
	ActionNone Action = iota
	ActionUp
	ActionDown
	ActionSelect
	ActionBack
	ActionQuit
	// ActionDelete is Backspace: while searching it deletes the last
	// character of the query; outside search mode it acts like
	// ActionBack.
	ActionDelete
)

func (a Action) String() string {
	switch a {
	case ActionUp:
		return "up"
	case ActionDown:
		return "down"
	case ActionSelect:
		return "select"
	case ActionBack:
		return "back"
	case ActionQuit:
		return "quit"
	case ActionDelete:
		return "delete"
	default:
		return "none"
	}
}

// Event is one unit of input delivered to the UI: a navigation intent
// or a typed character (never both, and never neither).
type Event struct {
	Act  Action // navigation intent (ActionNone for pure text)
	Rune rune   // typed character (0 for pure navigation)
}

func (e Event) String() string {
	if e.Rune != 0 {
		return fmt.Sprintf("text(%q)", e.Rune)
	}
	return e.Act.String()
}
