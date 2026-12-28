// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/gpu"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
)

// TestFrameSurvivesNestedFrameEvent checks that a frame event the platform
// delivers while a frame is being processed does not discard that frame.
// On Wayland, creating the EGL context of the first frame may dispatch
// window events, among them a new frame event. The test delivers one when
// the frame locks the context.
func TestFrameSurvivesNestedFrameEvent(t *testing.T) {
	w := new(Window)
	d := &testDriver{w: w}
	w.driver = d
	w.gpu = new(testGPU)
	w.ctx = &testContext{lock: func() {
		// The nested event arrives once, as the frame is drawn.
		d.nested++
		if d.nested == 1 {
			w.processEvent(testFrameEvent())
		}
	}}

	w.processEvent(testFrameEvent())
	evt, ok := w.nextEvent()
	if !ok {
		t.Fatal("no frame event")
	}
	e := evt.(FrameEvent)
	tag := new(int)
	ops := new(op.Ops)
	e.Source.Execute(key.FocusCmd{Tag: tag})
	for {
		if _, ok := e.Source.Event(key.FocusFilter{Target: tag}); !ok {
			break
		}
	}
	event.Op(ops, tag)
	e.Frame(ops)

	if d.nested != 1 {
		t.Fatalf("the context was locked %d times, want 1", d.nested)
	}
	if !w.queue.Source().Focused(tag) {
		t.Error("the frame's handler lost its focus: the router did not see the frame")
	}
	if _, ok := w.nextEvent(); !ok {
		t.Error("the nested frame event was not delivered")
	}
}

// TestInvalidateDuringFrameWakesTheWindowAgain checks that an
// Invalidate that comes while the program draws the frame of an earlier
// Invalidate is not lost. The program read its state at the start of
// that frame, so the change that the second Invalidate is for is not in
// it. The window must wake once more before it waits for events.
func TestInvalidateDuringFrameWakesTheWindowAgain(t *testing.T) {
	w := new(Window)
	d := &testDriver{w: w}
	w.driver = d
	w.gpu = new(testGPU)
	w.ctx = &testContext{lock: func() {}}

	// The window waits for events, and the program's other goroutine
	// asks for a frame.
	if _, ok := w.nextEvent(); ok {
		t.Fatal("an event before any came")
	}
	w.Invalidate()
	if d.invalidates != 1 {
		t.Fatalf("the driver got %d wake-ups, want 1", d.invalidates)
	}

	// The wake-up brings a frame, and the program starts to draw it.
	w.processEvent(testFrameEvent())
	evt, ok := w.nextEvent()
	if !ok {
		t.Fatal("no frame event")
	}
	// Its state changes now, and it asks for a frame again.
	w.Invalidate()
	evt.(FrameEvent).Frame(new(op.Ops))

	if _, ok := w.nextEvent(); ok {
		t.Fatal("an event after the frame")
	}
	if d.invalidates != 2 {
		t.Fatalf("the driver got %d wake-ups, want 2: the change after the frame's start is never drawn", d.invalidates)
	}

	// After that wake-up and its frame, the window waits, and the next
	// Invalidate wakes it as before.
	w.processEvent(testFrameEvent())
	evt, ok = w.nextEvent()
	if !ok {
		t.Fatal("no frame event after the second wake-up")
	}
	evt.(FrameEvent).Frame(new(op.Ops))
	if _, ok := w.nextEvent(); ok {
		t.Fatal("an event after the second frame")
	}
	if d.invalidates != 2 {
		t.Fatalf("the driver got %d wake-ups with no Invalidate, want 2", d.invalidates)
	}
	w.Invalidate()
	if d.invalidates != 3 {
		t.Fatalf("the driver got %d wake-ups, want 3", d.invalidates)
	}
}

func testFrameEvent() frameEvent {
	return frameEvent{FrameEvent: FrameEvent{Size: image.Pt(100, 100)}}
}

type testDriver struct {
	driver
	w           *Window
	nested      int
	invalidates int
}

func (d *testDriver) Invalidate() { d.invalidates++ }

func (d *testDriver) Frame(frame *op.Ops)                 { d.w.processFrame(frame, nil) }
func (d *testDriver) SetAnimating(bool)                   {}
func (d *testDriver) ShowTextInput(bool)                  {}
func (d *testDriver) SetInputHint(key.InputHint)          {}
func (d *testDriver) SetCursor(pointer.Cursor)            {}
func (d *testDriver) SetFileDropEnabled(bool)             {}
func (d *testDriver) EditorStateChanged(_, _ editorState) {}

type testContext struct {
	context
	lock func()
}

func (c *testContext) Lock() error                             { c.lock(); return nil }
func (c *testContext) Unlock()                                 {}
func (c *testContext) Present() error                          { return nil }
func (c *testContext) RenderTarget() (gpu.RenderTarget, error) { return nil, nil }

type testGPU struct{}

func (testGPU) Release()                                           {}
func (testGPU) Clear(color.NRGBA)                                  {}
func (testGPU) Frame(*op.Ops, gpu.RenderTarget, image.Point) error { return nil }
