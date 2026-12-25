// Package input defines the navigation actions the UI understands,
// independent of the physical input device (keyboard, D-pad, touch).
package input

// Action is a single navigation intent.
type Action int

const (
	ActionNone Action = iota
	ActionUp
	ActionDown
	ActionSelect
	ActionBack
	ActionQuit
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
	default:
		return "none"
	}
}
