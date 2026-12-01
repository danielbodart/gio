// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nowayland

package app

import (
	"testing"
	"time"

	"gioui.org/f32"
)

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

// TestMoveStartsOnlyWhenThePointerMoves checks that a press on a move area
// does not start a move by itself, so that a double click reaches the
// program, and that a drag still moves the window.
func TestMoveStartsOnlyWhenThePointerMoves(t *testing.T) {
	const slop = 3
	ms := time.Millisecond
	var g moveGesture

	// A double click with a little jitter: no move.
	g.press(1, f32.Pt(10, 10), 0)
	if _, ok := g.motion(f32.Pt(11, 12), 20*ms, slop); ok {
		t.Error("a motion within the slop started a move")
	}
	g.release()
	g.press(2, f32.Pt(11, 12), 120*ms)
	g.release()
	if _, ok := g.motion(f32.Pt(40, 12), 130*ms, slop); ok {
		t.Error("a motion with the button up started a move")
	}

	// A drag: the move starts with the serial of the press, once.
	g.press(3, f32.Pt(10, 10), time.Second)
	if serial, ok := g.motion(f32.Pt(14, 10), time.Second+10*ms, slop); !ok || serial != 3 {
		t.Errorf("a drag past the slop: move %v with serial %d, want true with 3", ok, serial)
	}
	if _, ok := g.motion(f32.Pt(30, 10), time.Second+20*ms, slop); ok {
		t.Error("a second motion started a second move")
	}

	// A press held past the double click time: any motion moves.
	g.press(4, f32.Pt(10, 10), 2*time.Second)
	if _, ok := g.motion(f32.Pt(11, 10), 2*time.Second+moveDelay, slop); !ok {
		t.Error("a motion after the double click time did not start a move")
	}
}
