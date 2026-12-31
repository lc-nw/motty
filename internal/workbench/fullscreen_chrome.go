package workbench

// fullscreenChromeHidden reports whether the native fullscreen window shows the
// terminal page on its own: the window bar, the sidebar and the search rail are
// all put away so the panes fill the screen. A remote desktop has its own
// fullscreen page (fullscreenDesktop) and keeps that layout.
func (state *State) fullscreenChromeHidden() bool {
	if !state.winChrome.fullscreen || state.winChrome.fullscreenSession != 0 {
		return false
	}
	return state.terminalPage()
}

// chromeTopHeight is the band the window chrome reserves above the content.
func (state *State) chromeTopHeight() float32 {
	if state.fullscreenChromeHidden() {
		return 0
	}
	return windowBarHeight
}
