// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nowayland

package app

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/unit"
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

// TestEveryCursorHasAShape checks that every Gio cursor that shows
// something has a cursor-shape protocol shape, so that the compositor
// never gets the invalid shape 0.
func TestEveryCursorHasAShape(t *testing.T) {
	if len(cursorShapes) != len(xCursor) {
		t.Fatalf("%d cursor shapes for %d cursors", len(cursorShapes), len(xCursor))
	}
	for c, shape := range cursorShapes {
		if c != int(pointer.CursorNone) && shape == 0 {
			t.Errorf("cursor %v has no shape", pointer.Cursor(c))
		}
	}
	// The numbers of the protocol's shape enum.
	for c, want := range map[pointer.Cursor]uint32{
		pointer.CursorDefault:                  1,
		pointer.CursorPointer:                  4,
		pointer.CursorText:                     9,
		pointer.CursorNorthWestSouthEastResize: 29,
	} {
		if got := cursorShapes[c]; got != want {
			t.Errorf("cursor %v has shape %d, want %d", c, got, want)
		}
	}
}

// TestCursorThemeAvoidsAMissingDefault checks that without
// XCURSOR_THEME the window asks for a theme that exists, so that
// libwayland-cursor does not fall back to its small built-in cursors,
// and that the size follows XCURSOR_SIZE or else is 24.
func TestCursorThemeAvoidsAMissingDefault(t *testing.T) {
	icons := t.TempDir()
	if err := os.MkdirAll(filepath.Join(icons, "Adwaita", "cursors"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"XCURSOR_PATH": "/nonexistent:" + icons}
	getenv := func(k string) string { return env[k] }
	check := func(wantTheme string, wantSize int) {
		t.Helper()
		if theme, size := cursorTheme(getenv); theme != wantTheme || size != wantSize {
			t.Errorf("env %v: theme %q size %d, want %q %d", env, theme, size, wantTheme, wantSize)
		}
	}

	check("Adwaita", 24)
	if err := os.MkdirAll(filepath.Join(icons, "default"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(icons, "default", "index.theme"), []byte("[Icon Theme]\nInherits=Adwaita\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check("default", 24)
	env["XCURSOR_SIZE"] = "48"
	check("default", 48)
	env["XCURSOR_SIZE"] = "big"
	check("default", 24)
	env["XCURSOR_THEME"] = "Bibata"
	check("Bibata", 24)

	// Without XCURSOR_PATH, the user's icon directories count.
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".icons", "default", "cursors"), 0o755); err != nil {
		t.Fatal(err)
	}
	env = map[string]string{"HOME": home}
	check("default", 24)
}

// TestScrollEventsCarryTheSourceStepsAndStop checks that a wheel notch
// gives its step count and source, that the lift of the fingers gives a
// ScrollStop at the axis stop's time, and that Gio's own fling is a
// Scroll of its own, marked kinetic, so that a program can tell it from
// the device.
func TestScrollEventsCarryTheSourceStepsAndStop(t *testing.T) {
	ms := time.Millisecond
	w := new(window)
	s := &w.scroll

	// One notch of a wheel on GNOME: an axis value of 10 and one step.
	s.source = axisSource(0)
	s.time, s.dist, s.steps = 5*ms, f32.Pt(0, 10), image.Pt(0, 1)
	evts := w.scrollEvents(f32.Point{})
	if len(evts) != 1 {
		t.Fatalf("a notch gave %d events, want 1", len(evts))
	}
	if e := evts[0]; e.Kind != pointer.Scroll || e.ScrollSource != pointer.ScrollSourceWheel ||
		e.ScrollSteps != f32.Pt(0, 1) || e.Scroll != f32.Pt(0, 100) || e.Time != 5*ms {
		t.Errorf("a notch gave %+v", e)
	}

	// Fingers: a distance with no steps, then the stop.
	s.source = axisSource(1)
	s.time, s.dist = 10*ms, f32.Pt(0, 3.5)
	s.stop, s.stopTime = true, 20*ms
	evts = w.scrollEvents(f32.Point{})
	if len(evts) != 2 {
		t.Fatalf("fingers gave %d events, want 2", len(evts))
	}
	if e := evts[0]; e.Kind != pointer.Scroll || e.ScrollSource != pointer.ScrollSourceFinger ||
		e.ScrollSteps != (f32.Point{}) || e.Scroll != f32.Pt(0, 3.5) {
		t.Errorf("fingers gave %+v", e)
	}
	if e := evts[1]; e.Kind != pointer.ScrollStop || e.ScrollSource != pointer.ScrollSourceFinger || e.Time != 20*ms {
		t.Errorf("the stop is %+v", e)
	}

	// The gathered state is gone, and a fling alone is kinetic.
	evts = w.scrollEvents(f32.Pt(0, 7))
	if len(evts) != 1 || evts[0].ScrollSource != pointer.ScrollSourceKinetic || evts[0].Scroll != f32.Pt(0, 7) {
		t.Errorf("a fling gave %+v, want one kinetic Scroll of 7", evts)
	}
	if evts := w.scrollEvents(f32.Point{}); len(evts) != 0 {
		t.Errorf("nothing gathered gave %+v", evts)
	}

	for v, want := range map[uint32]pointer.ScrollSource{
		2: pointer.ScrollSourceContinuous, 3: pointer.ScrollSourceWheelTilt, 4: pointer.ScrollSourceUnknown,
	} {
		if got := axisSource(v); got != want {
			t.Errorf("axis source %d is %v, want %v", v, got, want)
		}
	}
}

// TestAppIDOptionChangesTheAppID checks that the AppID option gives the
// app_id to set, that an unchanged AppID sets nothing, and that going
// back to an empty AppID sets the process-wide ID.
func TestAppIDOptionChangesTheAppID(t *testing.T) {
	var cnf Config
	cnf.apply(unit.Metric{}, []Option{AppID("example.surface")})
	if id, ok := appIDChange(Config{}, cnf); !ok || id != "example.surface" {
		t.Errorf("a new AppID: %q %v, want \"example.surface\" true", id, ok)
	}
	if _, ok := appIDChange(cnf, cnf); ok {
		t.Error("an unchanged AppID sets an app_id")
	}
	if id, ok := appIDChange(cnf, Config{}); !ok || id != ID {
		t.Errorf("an empty AppID: %q %v, want ID %q true", id, ok, ID)
	}
}
