// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nowayland

package app

import "testing"

// TestToplevelStatesSetTheMode checks that the states of a toplevel
// configure event set the window's mode and Tiled, so that a maximize, a
// restore or a tiling by the compositor reaches the program.
func TestToplevelStatesSetTheMode(t *testing.T) {
	w := new(window)
	steps := []struct {
		states  []uint32
		mode    WindowMode
		tiled   bool
		changed bool
	}{
		{nil, Windowed, false, false},
		{[]uint32{xdgStateMaximized}, Maximized, false, true},
		{[]uint32{xdgStateMaximized, xdgStateFullscreen}, Fullscreen, false, true},
		{nil, Windowed, false, true},
		{[]uint32{xdgStateTiledLeft, xdgStateTiledTop}, Windowed, true, true},
		{[]uint32{xdgStateTiledRight, xdgStateMaximized}, Maximized, true, true},
		{[]uint32{xdgStateTiledRight, xdgStateMaximized}, Maximized, true, false},
		{nil, Windowed, false, true},
	}
	for i, s := range steps {
		changed := w.applyToplevelStates(s.states)
		if w.config.Mode != s.mode || w.config.Tiled != s.tiled || changed != s.changed {
			t.Errorf("step %d, states %v: mode %v tiled %v changed %v, want %v %v %v",
				i, s.states, w.config.Mode, w.config.Tiled, changed, s.mode, s.tiled, s.changed)
		}
	}
}

// TestMinimizedWindowReturns checks that a minimized window does not stay
// minimized for good: xdg-shell has no minimized state, so the window
// returns to its mode when a configure event says it is not suspended, or
// when the user reaches it.
func TestMinimizedWindowReturns(t *testing.T) {
	w := new(window)
	w.applyToplevelStates([]uint32{xdgStateMaximized})
	// What Configure does for app.Minimized.Option().
	w.config.Mode = Minimized

	if w.applyToplevelStates([]uint32{xdgStateMaximized, xdgStateSuspended}); w.config.Mode != Minimized {
		t.Errorf("a suspended window: mode %v, want Minimized", w.config.Mode)
	}
	if !w.shown() || w.config.Mode != Maximized {
		t.Errorf("a minimized window that the user reaches: mode %v, want Maximized", w.config.Mode)
	}
	if w.shown() {
		t.Error("shown reported a change for a window that is not minimized")
	}

	w.config.Mode = Minimized
	if !w.applyToplevelStates(nil) || w.config.Mode != Windowed {
		t.Errorf("a configure event without suspended: mode %v, want Windowed", w.config.Mode)
	}
}
