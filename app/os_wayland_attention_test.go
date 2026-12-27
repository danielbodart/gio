// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nowayland

package app

import (
	"slices"
	"testing"

	"gioui.org/io/system"
)

// TestRequestAttentionActivatesWithAToken checks the requests of
// system.ActionRequestAttention on Wayland: an activation token for the
// window's surface, with no serial, and after the token is done, the
// activation of the surface with it. Without xdg-activation, and while
// a request is pending, the action sends nothing.
func TestRequestAttentionActivatesWithAToken(t *testing.T) {
	d, srv := newFakeDisplay(t)
	// sent makes the display send its requests: the wakeup ends the
	// dispatch's poll, after its flush.
	sent := func() []wlRequest {
		t.Helper()
		d.wakeup()
		if err := d.dispatch(); err != nil {
			t.Fatal(err)
		}
		return srv.requestArgs()
	}

	srv.send(2, 0, append(append([]uint32{1}, wlString("wl_compositor")...), 4)...)
	reqs := sent()
	if len(reqs) != 1 || reqs[0].obj != 2 || reqs[0].op != 0 {
		t.Fatalf("requests after the wl_compositor global: %v, want its bind", reqs)
	}
	// wl_registry.bind: name, interface, version, new_id.
	compositor := reqs[0].args[len(reqs[0].args)-1]
	w := &window{disp: d, surf: d.createSurface()}
	reqs = sent()
	if len(reqs) != 1 || reqs[0].obj != compositor || reqs[0].op != 0 {
		t.Fatalf("requests after create_surface: %v", reqs)
	}
	surf := reqs[0].args[0]

	w.Perform(system.ActionRequestAttention)
	if reqs := sent(); len(reqs) != 0 {
		t.Errorf("requests without xdg-activation: %v, want none", reqs)
	}

	srv.send(2, 0, append(append([]uint32{2}, wlString("xdg_activation_v1")...), 1)...)
	reqs = sent()
	if len(reqs) != 1 || reqs[0].obj != 2 || reqs[0].op != 0 {
		t.Fatalf("requests after the xdg_activation_v1 global: %v, want its bind", reqs)
	}
	activation := reqs[0].args[len(reqs[0].args)-1]

	w.Perform(system.ActionRequestAttention)
	reqs = sent()
	// get_activation_token, then the token's set_surface and commit.
	if len(reqs) != 3 || reqs[0].obj != activation || reqs[0].op != 1 {
		t.Fatalf("requests for attention: %v, want get_activation_token, set_surface, commit", reqs)
	}
	tok := reqs[0].args[0]
	if want := (wlRequest{tok, 2, []uint32{surf}}); !equalRequest(reqs[1], want) {
		t.Errorf("second request %v, want set_surface %v", reqs[1], want)
	}
	if want := (wlRequest{tok, 3, nil}); !equalRequest(reqs[2], want) {
		t.Errorf("third request %v, want commit %v", reqs[2], want)
	}

	w.Perform(system.ActionRequestAttention)
	if reqs := sent(); len(reqs) != 0 {
		t.Errorf("requests while a token is pending: %v, want none", reqs)
	}

	// xdg_activation_token_v1.done: the window activates its surface
	// with the token, and destroys the token.
	srv.send(tok, 0, wlString("token-1")...)
	if err := d.dispatch(); err != nil {
		t.Fatal(err)
	}
	reqs = srv.requestArgs()
	want := []wlRequest{
		{activation, 2, append(wlString("token-1"), surf)},
		{tok, 4, nil},
	}
	if !slices.EqualFunc(reqs, want, equalRequest) {
		t.Errorf("requests after done: %v, want activate and destroy %v", reqs, want)
	}
	if w.attention != nil {
		t.Error("the window keeps the token after done")
	}

	// A window that goes destroys its pending token.
	w.Perform(system.ActionRequestAttention)
	reqs = sent()
	if len(reqs) != 3 {
		t.Fatalf("requests for attention again: %v", reqs)
	}
	tok = reqs[0].args[0]
	w.dropAttention()
	if reqs := sent(); len(reqs) != 1 || !equalRequest(reqs[0], wlRequest{tok, 4, nil}) {
		t.Errorf("requests after dropAttention: %v, want the token's destroy", reqs)
	}
}

func equalRequest(a, b wlRequest) bool {
	return a.obj == b.obj && a.op == b.op && slices.Equal(a.args, b.args)
}
