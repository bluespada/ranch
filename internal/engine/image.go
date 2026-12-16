package engine

import (
	"slices"
	"strconv"

	"github.com/bluespada/ranch/pkg/element"
)

// imageSession keeps the pictures the terminal already holds and the sequences
// one frame owes the terminal. It is the sink an Image writes through while the
// frame is painted.
//
// The engine owns it because a picture outlives the element that drew it: a
// transmission is written once, and every later frame draws placeholder cells
// that reference it by id. The session deletes pictures the frame no longer
// uses, and closes the run by deleting whatever is left.
type imageSession struct {
	capability element.ImageCapability
	// resident is the set of image ids the terminal holds.
	resident map[uint32]struct{}
	// seen is the set of ids the current frame painted.
	seen map[uint32]struct{}
	// pending holds transmissions for the next flush, in paint order.
	pending []string
}

func newImageSession(capability element.ImageCapability) *imageSession {
	session := &imageSession{capability: capability}
	if capability.Protocol == element.ImageProtocolKitty && capability.Placeholders {
		session.resident = make(map[uint32]struct{})
		session.seen = make(map[uint32]struct{})
	}
	return session
}

// graphics reports the capability and sink handed to an element through Env. A
// session without the Kitty placeholder path returns a nil sink, so Image draws
// half-block cells.
func (s *imageSession) graphics() element.ImageGraphics {
	if s == nil || s.resident == nil {
		if s == nil {
			return element.ImageGraphics{}
		}
		return element.ImageGraphics{Protocol: s.capability.Protocol}
	}
	return element.ImageGraphics{
		Protocol:     s.capability.Protocol,
		Placeholders: s.capability.Placeholders,
		Sink:         s,
	}
}

// HasImage implements element.ImageSink.
func (s *imageSession) HasImage(id uint32) bool {
	_, ok := s.resident[id]
	return ok
}

// UseImage implements element.ImageSink. A non-empty sequence is queued for the
// frame writer, and an id already resident only marks the picture as used.
func (s *imageSession) UseImage(id uint32, sequence string) {
	if s == nil || s.resident == nil {
		return
	}
	s.seen[id] = struct{}{}
	if _, ok := s.resident[id]; ok {
		return
	}
	s.resident[id] = struct{}{}
	if sequence != "" {
		s.pending = append(s.pending, sequence)
	}
}

// Frame drains the sequences the painted frame owes the terminal and deletes
// every picture the frame did not use. Deletes come first so an id can be
// replaced in the same frame. They are emitted in ascending id order, so the
// bytes of a frame never depend on Go's map iteration order.
func (s *imageSession) Frame() []string {
	if s == nil || s.resident == nil {
		return nil
	}
	var unused []uint32
	for id := range s.resident {
		if _, ok := s.seen[id]; !ok {
			unused = append(unused, id)
		}
	}
	if len(unused) == 0 {
		out := append([]string(nil), s.pending...)
		s.pending = nil
		clear(s.seen)
		return out
	}
	slices.Sort(unused)
	out := make([]string, 0, len(unused)+len(s.pending))
	for _, id := range unused {
		out = append(out, deletePicture(id))
		delete(s.resident, id)
	}
	out = append(out, s.pending...)
	s.pending = nil
	clear(s.seen)
	return out
}

// Release deletes every picture the terminal holds, for the end of the run, in
// ascending id order so the teardown bytes are deterministic too.
func (s *imageSession) Release() []string {
	if s == nil || s.resident == nil {
		return nil
	}
	ids := make([]uint32, 0, len(s.resident))
	for id := range s.resident {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, deletePicture(id))
	}
	s.resident = make(map[uint32]struct{})
	s.seen = make(map[uint32]struct{})
	s.pending = nil
	return out
}

// deletePicture removes one picture and its data from the terminal.
func deletePicture(id uint32) string {
	return "\x1b_Ga=d,d=I,i=" + strconv.FormatUint(uint64(id), 10) + ",q=2\x1b\\"
}
