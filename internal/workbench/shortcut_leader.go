package workbench

import (
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// The leader is the WezTerm-style key table the user's WezTerm config binds to
// Command+A: the chord opens a table and the next key runs one of its commands.
// A table closes after leaderTimeout without a key, as a WezTerm key table
// times out, and Esc closes it at once. Resize keeps its table open and every
// key it takes restarts the timeout.
const (
	leaderTimeout   = 1000 * time.Millisecond
	leaderPaneOrder = "asdfqwer"
)

// leaderMode is the open key table, or none.
type leaderMode uint8

const (
	leaderModeNone leaderMode = iota
	// leaderModeCommand waits for the key after the leader chord.
	leaderModeCommand
	// leaderModePaneSelect waits for one of leaderPaneOrder and activates that
	// pane, as WezTerm's PaneSelect with the alphabet "asdfqwer" does.
	leaderModePaneSelect
	// leaderModeResize resizes the active pane on h/j/k/l until Esc or timeout.
	leaderModeResize
)

// leaderState is the open key table: which one, when it expires, and the chord
// of the key it took whose release is swallowed so a terminal that asked for
// releases never sees the end of a press it never saw.
type leaderState struct {
	mode    leaderMode
	until   time.Duration
	swallow keymap.Chord
}

// beginLeader opens the command table under the leader chord.
func (state *State) beginLeader() {
	state.leader = leaderState{mode: leaderModeCommand, until: state.now() + leaderTimeout}
}

// cancelLeader closes any open table.
func (state *State) cancelLeader() {
	state.leader = leaderState{}
}

// leaderShortcut takes a key while a leader table is open. handled is false
// when the table did not take the event and ordinary routing keeps it.
func (state *State) leaderShortcut(event gfx.KeyEvent, chord keymap.Chord) (gfx.EventResult, bool) {
	if event.Release {
		if state.leader.swallow.Valid() && state.leader.swallow == chord {
			state.leader.swallow = keymap.Chord{}
			return gfx.EventResult{Handled: true}, true
		}
		if state.leader.mode == leaderModeNone {
			return gfx.EventResult{}, false
		}
		return gfx.EventResult{Handled: true}, true
	}
	if state.leader.mode == leaderModeNone {
		return gfx.EventResult{}, false
	}
	now := state.now()
	if state.modal != modalNone || now > state.leader.until {
		state.cancelLeader()
		return gfx.EventResult{}, false
	}
	switch state.leader.mode {
	case leaderModeCommand:
		return state.leaderCommandKey(chord, now)
	case leaderModePaneSelect:
		return state.leaderPaneKey(chord)
	case leaderModeResize:
		return state.leaderResizeKey(chord, now)
	}
	return gfx.EventResult{}, false
}

// leaderCommandKey runs the command a key names in the leader table:
//
//	t          new tab
//	x / X      close pane / close tab
//	e / r      previous / next tab
//	- / =      split vertical / horizontal
//	z          toggle pane zoom
//	g          choose a pane by its letter in leaderPaneOrder
//	s          resize the active pane with h/j/k/l
//	Esc        close the table
//
// A key outside the table closes it and keeps its ordinary meaning.
func (state *State) leaderCommandKey(chord keymap.Chord, now time.Duration) (gfx.EventResult, bool) {
	if chord.Key == gfx.KeyEscape {
		state.leader = leaderState{swallow: chord}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	if chord.Key != gfx.KeyUnknown || chord.Modifiers&^gfx.ModifierShift != 0 {
		state.cancelLeader()
		return gfx.EventResult{}, false
	}
	shift := chord.Modifiers&gfx.ModifierShift != 0
	action := shortcutNone
	mode := leaderModeNone
	switch chord.Char {
	case 't':
		action = shortcutNewTab
	case 'x':
		if shift {
			action = shortcutCloseTab
		} else {
			action = shortcutPaneClose
		}
	case 'e':
		action = shortcutPreviousTab
	case 'r':
		action = shortcutNextTab
	case '-':
		action = shortcutPaneSplitVertical
	case '=':
		action = shortcutPaneSplitHorizontal
	case 'z':
		action = shortcutPaneMaximize
	case 'g':
		if !shift {
			mode = leaderModePaneSelect
		}
	case 's':
		if !shift {
			mode = leaderModeResize
		}
	}
	if mode != leaderModeNone {
		state.leader = leaderState{mode: mode, until: now + leaderTimeout, swallow: chord}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	if action == shortcutNone {
		state.cancelLeader()
		return gfx.EventResult{}, false
	}
	result := state.executeShortcut(action)
	result.Handled = true
	result.Repaint = true
	state.leader = leaderState{swallow: chord}
	return result, true
}

// leaderPaneKey activates the pane whose letter was pressed, counting panes in
// the active workspace's own order.
func (state *State) leaderPaneKey(chord keymap.Chord) (gfx.EventResult, bool) {
	if chord.Key == gfx.KeyEscape {
		state.leader = leaderState{swallow: chord}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	if chord.Key != gfx.KeyUnknown || chord.Modifiers != 0 {
		state.cancelLeader()
		return gfx.EventResult{}, false
	}
	index := strings.IndexByte(leaderPaneOrder, chord.Char)
	if index < 0 {
		state.cancelLeader()
		return gfx.EventResult{}, false
	}
	state.leader = leaderState{swallow: chord}
	if index < len(state.panes) {
		state.activatePane(state.deck.ActiveWorkspace(), state.panes[index].ID)
	}
	return gfx.EventResult{Handled: true, Repaint: true}, true
}

// leaderResizeKey resizes the active pane one step on h/j/k/l, the WezTerm
// resize_pane table, and keeps the table open for the next key.
func (state *State) leaderResizeKey(chord keymap.Chord, now time.Duration) (gfx.EventResult, bool) {
	if chord.Key == gfx.KeyEscape {
		state.leader = leaderState{swallow: chord}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	if chord.Key != gfx.KeyUnknown || chord.Modifiers != 0 {
		state.cancelLeader()
		return gfx.EventResult{}, false
	}
	var action shortcutAction
	switch chord.Char {
	case 'k':
		action = shortcutPaneResizeUp
	case 'j':
		action = shortcutPaneResizeDown
	case 'h':
		action = shortcutPaneResizeLeft
	case 'l':
		action = shortcutPaneResizeRight
	}
	if action == shortcutNone {
		state.cancelLeader()
		return gfx.EventResult{}, false
	}
	state.resizeActivePane(action)
	state.leader = leaderState{mode: leaderModeResize, until: now + leaderTimeout, swallow: chord}
	return gfx.EventResult{Handled: true, Repaint: true}, true
}
