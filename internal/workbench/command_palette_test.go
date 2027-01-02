package workbench

import (
	"fmt"
	"slices"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"motty/internal/fuzzy"
	layoutcore "motty/internal/workspace"
)

// clickCommandPaletteClose paints the open palette and clicks the dialog's close
// button in an event pass, as the window does.
func clickCommandPaletteClose(t testing.TB, state *State) {
	t.Helper()
	size := gfx.Size{Width: 1400, Height: 900}
	var canvas gfx.Canvas
	state.Paint(&canvas, size)
	var close gfx.ID
	for _, hit := range canvas.Hits() {
		if hit.Label == "Close dialog" && !hit.ID.IsZero() {
			close = hit.ID
			break
		}
	}
	if close.IsZero() {
		t.Fatal("the palette dialog has no close button")
	}
	canvas.Reset()
	canvas.BeginEventPass(close, gfx.ClickInfo{})
	state.Paint(&canvas, size)
	canvas.EndEventPass()
	if state.modal != modalNone {
		t.Fatalf("the close button left modal %d", state.modal)
	}
}

func paletteLists(state *State, label string) bool {
	for _, entry := range state.commandPalette.entries {
		if entry.label == label {
			return true
		}
	}
	return false
}

func commandPaletteRow(t testing.TB, state *State, target gfx.ID) int {
	t.Helper()
	for row, index := range state.commandPalette.visible {
		if state.commandPalette.entries[index].target == target {
			return row
		}
	}
	t.Fatalf("command palette target %d is not listed", target)
	return -1
}

func TestCommandPaletteNamesLocalSessionsAfterHost(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	state.activeSection = sectionTerminal
	for index, mention := range []string{"本机", "本机-2"} {
		id, pane, err := state.deck.Create(state.messages.LocalTerminalTitle)
		if err != nil {
			t.Fatal(err)
		}
		sessionID := uint32(index + 1)
		if err := state.deck.Bind(id, pane, layoutcore.SessionID(sessionID)); err != nil {
			t.Fatal(err)
		}
		state.sessions = append(state.sessions, Session{
			ID:      sessionID,
			HostID:  localHostID,
			Title:   state.messages.LocalTerminalTitle,
			Mention: mention,
		})
	}
	state.openCommandPalette()
	for index, name := range []string{"test-host.local", "test-host.local-2"} {
		expected := fmt.Sprintf(state.messages.CommandSwitchSessionFmt, name)
		found := false
		target := hitCommandSessionList.At(index + 1)
		for _, entry := range state.commandPalette.entries {
			if entry.target == target {
				if entry.label != expected || entry.primary != name {
					t.Fatalf("local session %d row = %q / %q, want %q", index+1, entry.label, entry.primary, expected)
				}
				found = true
			}
		}
		if !found {
			t.Fatalf("palette has no switch row for local session %d", index+1)
		}
	}
}

func setCommandPaletteQuery(state *State, query string) []string {
	state.commandPalette.search = text.Editor{}
	if query != "" {
		app.TextEvent{Kind: app.TextInsert, Text: query}.Apply(state.EditorFor(hitCommandPaletteSearch))
	}
	state.refreshCommandPalette()
	primaries := make([]string, 0, len(state.commandPalette.visible))
	for _, index := range state.commandPalette.visible {
		entry := &state.commandPalette.entries[index]
		primaries = append(primaries, entry.primaryName())
	}
	return primaries
}

func TestCommandPaletteRefreshesHostsWithoutLosingSelectedCommand(t *testing.T) {
	_, state, other := workspacePickerWindows(t)
	state.openCommandPalette()
	setCommandPaletteQuery(state, "host")
	palette := &state.commandPalette
	palette.selected = commandPaletteRow(t, state, hitAddHost)

	// An exact host name outranks the New Host command for this query.
	host := addStreamHost(other, Host{Label: "Host", Address: "192.0.2.87", User: "tester"})
	other.save()
	saved, ok := state.hostByCatalogID(host.CatalogID)
	if !ok {
		t.Fatal("the workspace window did not receive the host")
	}
	target := hitConnectPickList.At(int(saved.ID))
	if row := commandPaletteRow(t, state, target); row >= palette.selected {
		t.Errorf("new host row %d did not precede selection %d", row, palette.selected)
	}
	if got := palette.entries[palette.visible[palette.selected]].target; got != hitAddHost {
		t.Fatal("saving a host changed the selected command")
	}
	if got := setCommandPaletteQuery(state, host.Address); len(got) != 1 || got[0] != host.Label || palette.fallbackShown {
		t.Fatalf("address search found %v, want only the saved host", got)
	}
	setCommandPaletteQuery(state, "")
	for _, index := range palette.visible {
		if palette.entries[index].target == target {
			t.Fatal("saved hosts should only appear during a search")
		}
	}
}

func TestCommandPaletteExactSearchEnterConnectsSavedHost(t *testing.T) {
	world, options := newWorld(t)
	state := newTestState(t, options)
	host := addStreamHost(state, Host{Label: "Host", Address: "192.0.2.87", User: "tester"})
	state.openCommandPalette()
	setCommandPaletteQuery(state, "HOST")
	target := hitConnectPickList.At(int(host.ID))
	if row := commandPaletteRow(t, state, target); row != 0 {
		t.Fatalf("fuzzy search listed the saved host at row %d, want 0", row)
	}

	state.exactSearch = true
	state.applySearchMode()
	state.Key(gfx.KeyEvent{Key: gfx.KeyEnter, Target: hitCommandPaletteSearch})
	if len(world.configs) != 1 || world.configs[0].Host != host.Address {
		t.Fatalf("Enter in exact search did not dial the saved host: dial count %d, modal %v", len(world.configs), state.modal)
	}
}

func TestCommandPaletteExactSearchRanksLiteralFields(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	state.exactSearch = true
	state.openCommandPalette()
	palette := &state.commandPalette
	palette.snippets = true
	palette.entries = nil
	palette.addDetailed("Beta", "token", gfx.ID{})
	palette.add("Command", gfx.ID{})
	palette.entries[len(palette.entries)-1].setSnippet(&snippet{Name: "Command", Command: "echo beta release token"})
	palette.addDetailed("Details", "beta release token", gfx.ID{})
	palette.add("Token beta dashboards", gfx.ID{})
	palette.add("New Host", gfx.ID{})
	palette.add("关机", gfx.ID{})
	palette.entries[len(palette.entries)-1].setSnippet(&snippet{Name: "关机", Command: "shutdown"})

	if got, want := setCommandPaletteQuery(state, "TOKEN beta"), []string{"Token beta dashboards", "Details", "Command", "Beta"}; !slices.Equal(got, want) {
		t.Errorf("exact search order = %v, want %v", got, want)
	}
	for _, query := range []string{"nh", "gj"} {
		if got := setCommandPaletteQuery(state, query); len(got) != 0 {
			t.Errorf("nonliteral query %q returned %v", query, got)
		}
	}
}

// A snippet named in Chinese is found by its pinyin initials or syllables in
// the snippet picker and the Snippets page search, the way the connect picker
// finds a host by pinyin.
func TestSnippetNamePinyinFindsInSnippetPickerAndPageSearch(t *testing.T) {
	_, options := newWorld(t)
	seedSnippets(t, options,
		snippet{Name: "关机", Command: "shutdown -h now"},
		snippet{Name: "重启 nginx", Command: "systemctl restart nginx"},
	)
	state := newTestState(t, options)
	if len(state.snippets.list) != 2 {
		t.Fatalf("loaded %d snippets, want 2", len(state.snippets.list))
	}
	state.commandPalette.snippets = true
	state.snippetSend.target = sendCurrent
	state.rebuildSnippetPicker()
	state.commandPalette.search.Insert("gj")
	state.refreshCommandPalette()
	commandPaletteRow(t, state, hitSnippetSendList.At(0))

	state.commandPalette.search = text.Editor{}
	state.commandPalette.search.Insert("cq")
	state.refreshCommandPalette()
	commandPaletteRow(t, state, hitSnippetSendList.At(1))

	state.snippets.treeSearch.Insert("gj")
	state.rebuildSnippetTreeRows()
	if len(state.snippets.visible) != 1 || state.snippets.list[state.snippets.visible[0]].Name != "关机" {
		t.Fatalf("Snippets page search for pinyin listed %v, want only 关机", state.snippets.visible)
	}
}

// Every command row is found by the pinyin initials or syllables of its Han
// characters, as the connect picker finds host names: a snippet name, a command
// label and the words of a label whose primary name is something else. A name
// in Latin letters keeps its text search, and a keyword that is not pinyin
// matches nothing.
func TestPalettePinyinMatchesCommandName(t *testing.T) {
	row := commandPaletteEntry{label: "关闭标签页", primary: "关闭标签页", search: "关闭标签页"}
	for _, query := range []string{"gb", "gbbqy", "guanbi", "guanbibiaoqianye"} {
		compiled := fuzzy.Compile(query)
		if _, ok := scorePaletteEntry(0, &row, compiled, paletteQueryMinScore(query), []string{query}); !ok {
			t.Errorf("palette did not match a command name by pinyin %q", query)
		}
	}
	// The visible label is read beside the primary name, so the rows that switch
	// to a session answer 「切换」 although their primary name is the title.
	switchRow := commandPaletteEntry{label: "切换 AI 助手", primary: "切换 AI 助手", search: "切换 ai 助手"}
	for _, query := range []string{"qh", "qie", "qiehuan"} {
		compiled := fuzzy.Compile(query)
		if _, ok := scorePaletteEntry(0, &switchRow, compiled, paletteQueryMinScore(query), []string{query}); !ok {
			t.Errorf("palette did not match a switch command by pinyin %q", query)
		}
	}
	sessionRow := commandPaletteEntry{label: "切换到 web-01", primary: "web-01", search: "切换到 web-01"}
	compiled := fuzzy.Compile("qie")
	if _, ok := scorePaletteEntry(0, &sessionRow, compiled, paletteQueryMinScore("qie"), []string{"qie"}); !ok {
		t.Fatal("a session switch row was not matched by the words of its label")
	}
	latin := commandPaletteEntry{label: "Deploy", primary: "Deploy", search: "deploy"}
	compiled = fuzzy.Compile("gj")
	if _, ok := scorePaletteEntry(0, &latin, compiled, paletteQueryMinScore("gj"), []string{"gj"}); ok {
		t.Fatal("a name in Latin letters matched a pinyin query")
	}
	if matchesPinyinWords("关机", []string{"GJ"}) || matchesPinyinWords("关机", []string{"关"}) {
		t.Fatal("a non-pinyin keyword matched a name")
	}
}

// A search lists the commands that switch something — 「切换 AI 助手」,
// 「切换到 xxx」, 「切换到纯本地终端」 — ahead of its other matches, even when
// another row matched its text more closely; the unfiltered list is unchanged.
func TestCommandPaletteSearchRanksSwitchCommandsFirst(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	state.openCommandPalette()
	palette := &state.commandPalette
	palette.entries = nil
	palette.add("Qie Tool", hitSettings)
	palette.add("关闭标签页", hitSettings)
	palette.addSwitch("切换 AI 助手", hitAIToggle)
	palette.addSwitch("切换到 会话一", hitPaneNext)
	palette.addSwitch("切换到纯本地终端", hitTerminalOnlyToggle)
	palette.filtered = false

	if got, want := setCommandPaletteQuery(state, "qie"), []string{"切换 AI 助手", "切换到 会话一", "切换到纯本地终端", "Qie Tool"}; !slices.Equal(got, want) {
		t.Errorf("search for qie = %v, want %v", got, want)
	}
	if got, want := setCommandPaletteQuery(state, "qiehuan"), []string{"切换 AI 助手", "切换到 会话一", "切换到纯本地终端"}; !slices.Equal(got, want) {
		t.Errorf("search for qiehuan = %v, want %v", got, want)
	}
	if got, want := setCommandPaletteQuery(state, "guanbi"), []string{"关闭标签页"}; !slices.Equal(got, want) {
		t.Errorf("search for guanbi = %v, want %v", got, want)
	}
	// Without a query the list keeps its own order: no switch row is moved up.
	got := setCommandPaletteQuery(state, "")
	want := []string{"Qie Tool", "关闭标签页", "切换 AI 助手", "切换到 会话一", "切换到纯本地终端"}
	if !slices.Equal(got, want) {
		t.Errorf("unfiltered list = %v, want %v", got, want)
	}
}

// A saved host is found by a word in its notes, in the command palette and in
// the new-tab connect picker, by text and by pinyin, as the hosts page finds it.
func TestCommandPaletteAndConnectPickerSearchHostNotes(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	host := addStreamHost(state, Host{Label: "web-01", Address: "192.0.2.87", User: "tester", Notes: "重庆备用节点"})
	target := hitConnectPickList.At(int(host.ID))

	state.openCommandPalette()
	for _, query := range []string{"备用", "cq"} {
		if got := setCommandPaletteQuery(state, query); len(got) == 0 || got[0] != host.Label {
			t.Fatalf("palette search %q listed %v, want the host by its notes", query, got)
		}
	}
	state.closeCommandPalette()

	state.openConnectPicker()
	for _, query := range []string{"备用", "cq"} {
		setCommandPaletteQuery(state, query)
		if row := commandPaletteRow(t, state, target); row != 0 {
			t.Fatalf("connect picker search %q listed the host at row %d, want 0", query, row)
		}
	}
}

// A「切换到」row is found by a word in the notes of the host its session is
// connected to, by text and by pinyin, and ranks ahead of its other matches.
func TestCommandPaletteSwitchRowsSearchHostNotes(t *testing.T) {
	_, options := newWorld(t)
	state := newTestState(t, options)
	host := addStreamHost(state, Host{Label: "web-01", Address: "192.0.2.87", User: "tester", Notes: "重庆备用节点"})
	state.sessions = append(state.sessions, Session{ID: 7, HostID: host.ID, Title: host.Label, host: host})
	state.openCommandPalette()
	for _, query := range []string{"备用", "cq"} {
		if got := setCommandPaletteQuery(state, query); len(got) == 0 || got[0] != host.Label {
			t.Fatalf("palette search %q listed %v, want the switch row %q first", query, got, host.Label)
		}
	}
}
