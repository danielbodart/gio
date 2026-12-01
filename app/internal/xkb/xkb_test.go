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

// keyEvent is the key.Event that a press of a key gives.
func keyEvent(t *testing.T, x *Context, keyCode uint32) key.Event {
	t.Helper()
	_, events := x.DispatchKey(keyCode, key.Press)
	for _, e := range events {
		if e, ok := e.(key.Event); ok {
			return e
		}
	}
	t.Fatalf("the key %d gave no key.Event, only %v", keyCode, events)
	return key.Event{}
}

func TestKeyEventGivesTheUnshiftedCharacter(t *testing.T) {
	x := newContext(t, "gb")
	tests := []struct {
		name      string
		keyCode   uint32
		shift     bool
		want      key.Name
		unshifted rune
	}{
		{"3", 4 + 8, false, "3", '3'},
		// The UK layout's Shift+3 is the pound sign, which is not in
		// ASCII.
		{"Shift+3", 4 + 8, true, "£", '3'},
		{"Shift+2", 3 + 8, true, "\"", '2'},
		{"Shift+'", 40 + 8, true, "@", '\''},
		{"Shift+`", 41 + 8, true, "¬", '`'},
		{"Shift+A", 30 + 8, true, "A", 'a'},
		{"Escape", 1 + 8, false, key.NameEscape, 0},
	}
	for _, tt := range tests {
		if tt.shift {
			x.updateKey(keyLeftShift, true)
		}
		e := keyEvent(t, x, tt.keyCode)
		if tt.shift {
			x.updateKey(keyLeftShift, false)
		}
		if e.Name != tt.want || e.Unshifted != tt.unshifted || e.Keypad {
			t.Errorf("%s: got name %q unshifted %q keypad %v, want %q %q false", tt.name, e.Name, e.Unshifted, e.Keypad, tt.want, tt.unshifted)
		}
	}
}

func TestKeypadKeysAreMarked(t *testing.T) {
	x := newContext(t, "gb")
	const (
		key1   = 2 + 8
		keyKP1 = 79 + 8
	)
	tap(x, keyNumLock)
	if e := keyEvent(t, x, key1); e.Name != "1" || e.Keypad {
		t.Errorf("the 1 key: %q keypad %v, want \"1\" false", e.Name, e.Keypad)
	}
	if e := keyEvent(t, x, keyKP1); e.Name != "1" || !e.Keypad {
		t.Errorf("the keypad 1 key with Num Lock on: %q keypad %v, want \"1\" true", e.Name, e.Keypad)
	}
	tap(x, keyNumLock)
	if e := keyEvent(t, x, keyKP1); e.Name != key.NameEnd || !e.Keypad {
		t.Errorf("the keypad 1 key with Num Lock off: %q keypad %v, want %q true", e.Name, e.Keypad, key.NameEnd)
	}
}
