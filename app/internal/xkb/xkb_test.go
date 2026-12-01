// SPDX-License-Identifier: Unlicense OR MIT

//go:build (linux && !android) || freebsd || openbsd

package xkb

import (
	"testing"

	"gioui.org/io/key"
)

// XKB keycodes of a PC keyboard: the evdev code plus 8.
const (
	keyLeftShift = 42 + 8
	keyCapsLock  = 58 + 8
	keyNumLock   = 69 + 8
)

// newContext is a Context with the keymap of an XKB layout.
func newContext(t *testing.T, layout string) *Context {
	t.Helper()
	x, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Destroy)
	if err := x.loadKeymapNames(layout); err != nil {
		t.Fatal(err)
	}
	return x
}

// tap presses and releases a key.
func tap(x *Context, keyCode uint32) {
	x.updateKey(keyCode, true)
	x.updateKey(keyCode, false)
}

func TestLockKeysAreModifiers(t *testing.T) {
	x := newContext(t, "gb")
	if m := x.Modifiers(); m != 0 {
		t.Fatalf("modifiers before a lock key: %v", m)
	}
	tap(x, keyCapsLock)
	if m := x.Modifiers(); m != key.ModCapsLock {
		t.Errorf("modifiers with Caps Lock on: %v, want %v", m, key.ModCapsLock)
	}
	tap(x, keyNumLock)
	if m := x.Modifiers(); m != key.ModCapsLock|key.ModNumLock {
		t.Errorf("modifiers with both locks on: %v, want %v", m, key.ModCapsLock|key.ModNumLock)
	}
	x.updateKey(keyLeftShift, true)
	if m := x.Modifiers(); m != key.ModShift|key.ModCapsLock|key.ModNumLock {
		t.Errorf("modifiers with Shift held: %v", m)
	}
	x.updateKey(keyLeftShift, false)
	tap(x, keyCapsLock)
	tap(x, keyNumLock)
	if m := x.Modifiers(); m != 0 {
		t.Errorf("modifiers with both locks off again: %v", m)
	}
}
