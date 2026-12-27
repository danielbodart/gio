// SPDX-License-Identifier: Unlicense OR MIT

//go:build ((linux && !android) || freebsd) && !nowayland

package app

import (
	"encoding/binary"
	"strconv"
	"testing"

	syscall "golang.org/x/sys/unix"
)

// fakeCompositor is the server end of a Wayland connection, with only
// what newWLDisplay needs: it answers each wl_display.sync, and has no
// globals until the test sends one.
type fakeCompositor struct {
	t  *testing.T
	fd int
}

// send writes one event: the object, the opcode and the arguments, each
// already encoded as 32-bit words.
func (s *fakeCompositor) send(obj, opcode uint32, args ...uint32) {
	msg := make([]byte, 8+4*len(args))
	binary.LittleEndian.PutUint32(msg, obj)
	binary.LittleEndian.PutUint32(msg[4:], uint32(len(msg))<<16|opcode)
	for i, a := range args {
		binary.LittleEndian.PutUint32(msg[8+4*i:], a)
	}
	if _, err := syscall.Write(s.fd, msg); err != nil {
		s.t.Fatalf("writing an event: %v", err)
	}
}

// wlRequest is a request that the client sent: its object, its opcode
// and its arguments as 32-bit words.
type wlRequest struct {
	obj, op uint32
	args    []uint32
}

// requests reads the requests that the client has sent, without waiting,
// and returns each as its object and opcode.
func (s *fakeCompositor) requests() [][2]uint32 {
	var reqs [][2]uint32
	for _, r := range s.requestArgs() {
		reqs = append(reqs, [2]uint32{r.obj, r.op})
	}
	return reqs
}

// requestArgs reads the requests that the client has sent, without
// waiting, with their arguments.
func (s *fakeCompositor) requestArgs() []wlRequest {
	var reqs []wlRequest
	buf := make([]byte, 4096)
	n, err := syscall.Read(s.fd, buf)
	if err == syscall.EAGAIN {
		return nil
	}
	if err != nil {
		s.t.Fatalf("reading the requests: %v", err)
	}
	for b := buf[:n]; len(b) >= 8; {
		size := int(binary.LittleEndian.Uint32(b[4:]) >> 16)
		if size < 8 || size > len(b) {
			s.t.Fatalf("a request of %d bytes in %d", size, len(b))
		}
		r := wlRequest{obj: binary.LittleEndian.Uint32(b), op: binary.LittleEndian.Uint32(b[4:]) & 0xffff}
		for i := 8; i+4 <= size; i += 4 {
			r.args = append(r.args, binary.LittleEndian.Uint32(b[i:]))
		}
		reqs = append(reqs, r)
		if r.obj == 1 && r.op == 0 {
			// wl_display.sync: wl_callback.done, then
			// wl_display.delete_id.
			cb := r.args[0]
			s.send(cb, 0, 0)
			s.send(1, 1, cb)
		}
		b = b[size:]
	}
	return reqs
}

// wlString encodes a string argument: its length with the NUL, then the
// bytes, padded to 32 bits.
func wlString(v string) []uint32 {
	b := make([]byte, (len(v)+1+3)/4*4)
	copy(b, v)
	words := []uint32{uint32(len(v) + 1)}
	for i := 0; i < len(b); i += 4 {
		words = append(words, binary.LittleEndian.Uint32(b[i:]))
	}
	return words
}

// newFakeDisplay connects a wlDisplay to a fakeCompositor, past the
// roundtrips of newWLDisplay. The compositor's socket does not block.
func newFakeDisplay(t *testing.T) (*wlDisplay, *fakeCompositor) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	srv := &fakeCompositor{t: t, fd: fds[0]}
	t.Cleanup(func() { syscall.Close(fds[0]) })
	// libwayland takes the client end from WAYLAND_SOCKET.
	t.Setenv("WAYLAND_SOCKET", strconv.Itoa(fds[1]))
	// The two roundtrips of newWLDisplay, answered from here.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for syncs := 0; syncs < 2; {
			var pfd = []syscall.PollFd{{Fd: int32(srv.fd), Events: syscall.POLLIN}}
			if _, err := syscall.Poll(pfd, 5000); err != nil {
				return
			}
			for _, r := range srv.requests() {
				if r == [2]uint32{1, 0} {
					syncs++
				}
			}
		}
	}()
	d, err := newWLDisplay()
	<-done
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.destroy)
	if err := syscall.SetNonblock(srv.fd, true); err != nil {
		t.Fatal(err)
	}
	srv.requests()
	return d, srv
}

// TestDispatchSendsTheHandlersRequests checks that the requests an event
// handler makes, such as the ack of a configure, leave before dispatch
// returns, so before the program sees the events. The program may act on
// them at once, for example by asking the compositor to change the
// window, and the compositor must have the ack by then.
func TestDispatchSendsTheHandlersRequests(t *testing.T) {
	d, srv := newFakeDisplay(t)

	// wl_registry.global for a wl_compositor: the handler binds it.
	srv.send(2, 0, append(append([]uint32{1}, wlString("wl_compositor")...), 4)...)
	if err := d.dispatch(); err != nil {
		t.Fatal(err)
	}
	if d.compositor == nil {
		t.Fatal("the registry handler did not run")
	}
	// wl_registry.bind is request 0 on the registry, object 2.
	reqs := srv.requests()
	if len(reqs) != 1 || reqs[0] != [2]uint32{2, 0} {
		t.Errorf("requests after dispatch: %v, want the bind [[2 0]]", reqs)
	}
}
