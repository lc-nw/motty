package workbench

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/text"
	layoutcore "motty/internal/workspace"
)

// leaderChord binds the leader to Command+A, as the user's WezTerm config does,
// because the build ships the table without a default chord. Command+A is the
// default of Select all, which the user unbound to give the key to the leader.
func leaderChord(t *testing.T, state *State) keymap.Chord {
	t.Helper()
	chord := keymap.Chord{Modifiers: keymap.Primary, Char: 'a'}
	state.shortcuts.unbind(shortcutSelectAll)
	if _, ok := state.shortcuts.bind(shortcutLeader, chord); !ok {
		t.Fatalf("could not bind the leader to %s", chord.Label())
	}
	return chord
}

// pressShortcut sends a printable chord the way OnShortcut delivers it.
func pressShortcut(state *State, modifiers gfx.Modifiers, char string) gfx.EventResult {
	return state.Shortcut(gfx.KeyEvent{Modifiers: modifiers, Text: char})
}

func TestRenameTabShortcutOpensInlineRename(t *testing.T) {
	state, _, _, _ := liveSession(t)
	result := pressShortcut(state, keymap.Primary, "n")
	if !result.Handled || !state.tabInlineActive() {
		t.Fatalf("Command+N result=%+v inline=%v", result, state.tabInlineActive())
	}
	workspace := state.deck.ActiveWorkspace()
	if state.tabInline.workspace != workspace {
		t.Fatalf("inline rename edits workspace %d, want active %d", state.tabInline.workspace, workspace)
	}
	state.tabInline.editor = text.Editor{}
	state.tabInline.editor.Insert("构建主机")
	if !state.commitTabInline() {
		t.Fatal("commit refused")
	}
	index, ok := state.workspaceTab(workspace)
	if !ok {
		t.Fatalf("workspace %d has no tab", workspace)
	}
	if got := state.tabBaseLabel(state.workspaceTabs[index]); got != "构建主机" {
		t.Fatalf("renamed tab title = %q, want %q", got, "构建主机")
	}
}

func TestLeaderTableRunsCommandsAndEmitsOneKey(t *testing.T) {
	state, _, _, _ := liveSession(t)
	chord := leaderChord(t, state)
	if result := pressShortcut(state, chord.Modifiers, string(chord.Char)); !result.Handled || state.leader.mode != leaderModeCommand {
		t.Fatalf("leader chord result=%+v mode=%v", result, state.leader.mode)
	}
	// The release of the leader chord is swallowed and leaves the table open.
	if result := state.Shortcut(gfx.KeyEvent{Modifiers: chord.Modifiers, Text: string(chord.Char), Release: true}); !result.Handled || state.leader.mode != leaderModeCommand {
		t.Fatalf("leader release result=%+v mode=%v", result, state.leader.mode)
	}
	// The table's '-' splits the active pane vertically (WezTerm SplitVertical).
	if result := pressShortcut(state, 0, "-"); !result.Handled {
		t.Fatalf("leader '-' was not consumed: %+v", result)
	}
	if got := len(state.Panes(nil)); got != 2 {
		t.Fatalf("panes after leader '-' = %d, want 2", got)
	}
	if state.leader.mode != leaderModeNone {
		t.Fatalf("table stayed open after a command: %v", state.leader.mode)
	}
	// The release of the key the table took is swallowed too.
	if state.leader.swallow != (keymap.Chord{Char: '-'}) {
		t.Fatalf("swallowed release = %+v", state.leader.swallow)
	}
	if result := state.Shortcut(gfx.KeyEvent{Text: "-", Release: true}); !result.Handled {
		t.Fatal("the release of the consumed key was not swallowed")
	}
	if state.leader.swallow.Valid() {
		t.Fatalf("swallow not cleared: %+v", state.leader.swallow)
	}
}

func TestLeaderTableClosesOnEscapeUnmatchedKeyAndTimeout(t *testing.T) {
	state, _, _, _ := liveSession(t)
	now := time.Duration(10) * time.Second
	state.options.Now = func() time.Duration { return now }
	chord := leaderChord(t, state)
	pressShortcut(state, chord.Modifiers, string(chord.Char))

	if result := state.Key(gfx.KeyEvent{Key: gfx.KeyEscape}); !result.Handled || state.leader.mode != leaderModeNone {
		t.Fatalf("Escape result=%+v mode=%v", result, state.leader.mode)
	}

	pressShortcut(state, chord.Modifiers, string(chord.Char))
	now += 2 * leaderTimeout
	if result := pressShortcut(state, 0, "-"); state.leader.mode != leaderModeNone {
		t.Fatalf("expired table stayed open: result=%+v mode=%v", result, state.leader.mode)
	}
	if got := len(state.Panes(nil)); got != 1 {
		t.Fatalf("an expired table ran its command: panes=%d", got)
	}

	pressShortcut(state, chord.Modifiers, string(chord.Char))
	// A key outside the table closes it and keeps its ordinary meaning.
	pressShortcut(state, 0, "q")
	if state.leader.mode != leaderModeNone {
		t.Fatalf("an unmatched key left the table open: %v", state.leader.mode)
	}
}

func TestLeaderPaneSelectActivatesPaneByLetter(t *testing.T) {
	state, _, _, _ := liveSession(t)
	if !state.splitActivePane(layoutcore.Horizontal) {
		t.Fatal("split")
	}
	panes := state.Panes(nil)
	if len(panes) != 2 {
		t.Fatalf("panes = %d, want 2", len(panes))
	}
	chord := leaderChord(t, state)
	pressShortcut(state, chord.Modifiers, string(chord.Char))
	pressShortcut(state, 0, "g")
	if state.leader.mode != leaderModePaneSelect {
		t.Fatalf("leader g left mode %v", state.leader.mode)
	}
	if result := pressShortcut(state, 0, "a"); !result.Handled {
		t.Fatalf("pane letter was not consumed: %+v", result)
	}
	if state.leader.mode != leaderModeNone {
		t.Fatal("pane select stayed open")
	}
	if want := panes[0].SessionID; state.activeSessionID != want {
		t.Fatalf("active session = %d, want first pane %d", state.activeSessionID, want)
	}
}

func TestLeaderResizeTableStaysOpenUntilTimeout(t *testing.T) {
	state, _, _, _ := liveSession(t)
	if !state.splitActivePane(layoutcore.Horizontal) {
		t.Fatal("split")
	}
	now := time.Duration(5) * time.Second
	state.options.Now = func() time.Duration { return now }
	active := state.deck.ActivePane(state.deck.ActiveWorkspace())
	boundsOf := func() FractionBounds {
		for _, pane := range state.Panes(nil) {
			if pane.ID == active {
				return pane.Bounds
			}
		}
		t.Fatal("active pane missing")
		return FractionBounds{}
	}
	before := boundsOf()
	chord := leaderChord(t, state)
	pressShortcut(state, chord.Modifiers, string(chord.Char))
	pressShortcut(state, 0, "s")
	if state.leader.mode != leaderModeResize {
		t.Fatalf("leader s left mode %v", state.leader.mode)
	}
	if result := pressShortcut(state, 0, "h"); !result.Handled || state.leader.mode != leaderModeResize {
		t.Fatalf("resize key result=%+v mode=%v", result, state.leader.mode)
	}
	if after := boundsOf(); after == before {
		t.Fatalf("h did not resize the pane: %+v", after)
	}
	// Every key restarts the timeout; past it the table closes and the key is
	// no longer a resize step.
	now += 2 * leaderTimeout
	pressShortcut(state, 0, "l")
	if state.leader.mode != leaderModeNone {
		t.Fatalf("an expired resize table stayed open: %v", state.leader.mode)
	}
	// Escape closes the table at once.
	pressShortcut(state, chord.Modifiers, string(chord.Char))
	pressShortcut(state, 0, "s")
	if result := state.Key(gfx.KeyEvent{Key: gfx.KeyEscape}); !result.Handled || state.leader.mode != leaderModeNone {
		t.Fatalf("Escape result=%+v mode=%v", result, state.leader.mode)
	}
}
