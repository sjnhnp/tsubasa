// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package frame

const maxReasmBytes = 8 << 20

// Reassembler rebuilds messages that the sizing layer split into FRAG frames.
// It tolerates reordering and duplicate fragments, and bounds its memory by
// dropping the oldest incomplete messages once too many messages or buffered
// bytes are in flight (lossy by design: the payload is UDP, which may be lost
// anyway).
type Reassembler struct {
	msgs       map[uint16]*partial
	head, tail *partial // FIFO order: head is oldest, tail is newest
	cap        int
	bytes      int
	maxBytes   int
}

type span struct{ lo, hi int }

type partial struct {
	id         uint16
	seq        uint32
	buf        []byte
	spans      []span // sorted, non-overlapping, non-adjacent covered intervals [lo, hi)
	got        int
	prev, next *partial
}

// NewReassembler returns a reassembler holding at most maxInFlight partial
// messages (<=0 selects a sane default).
func NewReassembler(maxInFlight int) *Reassembler {
	if maxInFlight <= 0 {
		maxInFlight = 512
	}
	return &Reassembler{
		msgs:     make(map[uint16]*partial),
		cap:      maxInFlight,
		maxBytes: maxReasmBytes,
	}
}

// Push feeds one FRAG frame. It returns the complete message and true once the
// last outstanding fragment for that message arrives; otherwise nil, false.
func (r *Reassembler) Push(f Frame) ([]byte, bool) {
	if f.Type != TypeFrag {
		return nil, false
	}
	if f.Total == 0 {
		// An empty datagram is complete by itself. Drop an older incomplete
		// message with the same wrapped MsgID so it cannot remain resident until
		// an unrelated capacity eviction.
		if p := r.msgs[f.MsgID]; p != nil {
			if int32(f.Seq-p.seq) < 0 {
				return nil, false
			}
			r.remove(p)
		}
		return []byte{}, true
	}
	total := int(f.Total)
	start := int(f.Off)
	if start+len(f.Data) > total || total > r.maxBytes {
		return nil, false // out of bounds (cannot happen for our own splitter)
	}
	p := r.msgs[f.MsgID]
	if p != nil && p.seq != f.Seq {
		// Ignore stale fragments from an older message reusing this msgID.
		if int32(f.Seq-p.seq) < 0 {
			return nil, false
		}
		r.remove(p)
		p = nil
	} else if p != nil && len(p.buf) != total {
		r.remove(p)
		p = nil
	}
	if p == nil {
		// New message, or a msgID reused after wrap. Seq is part of the partial
		// identity so stale fragments cannot mix into a fresh same-size message.
		p = &partial{
			id:  f.MsgID,
			seq: f.Seq,
			buf: make([]byte, total),
		}
		r.msgs[f.MsgID] = p
		r.appendTail(p)
		r.bytes += len(p.buf)
		r.evict()
	}
	if len(f.Data) == 0 {
		return nil, false
	}
	copy(p.buf[start:], f.Data)
	p.cover(start, start+len(f.Data))
	if p.got >= len(p.buf) {
		r.remove(p)
		return p.buf, true
	}
	return nil, false
}

// cover records [lo, hi) as covered in p.spans and updates p.got with the
// newly covered byte count. Caller guarantees 0 <= lo < hi <= len(p.buf).
func (p *partial) cover(lo, hi int) {
	i := 0
	for i < len(p.spans) && p.spans[i].hi < lo {
		i++
	}
	newLo, newHi := lo, hi
	j := i
	covered := 0
	for j < len(p.spans) && p.spans[j].lo <= hi {
		if p.spans[j].lo < newLo {
			newLo = p.spans[j].lo
		}
		if p.spans[j].hi > newHi {
			newHi = p.spans[j].hi
		}
		covered += p.spans[j].hi - p.spans[j].lo
		j++
	}
	p.got += (newHi - newLo) - covered
	merged := span{newLo, newHi}
	if i == j {
		p.spans = append(p.spans, span{})
		copy(p.spans[i+1:], p.spans[i:])
		p.spans[i] = merged
		return
	}
	p.spans[i] = merged
	if i+1 < j {
		copy(p.spans[i+1:], p.spans[j:])
		p.spans = p.spans[:len(p.spans)-(j-i-1)]
	}
}

func (r *Reassembler) appendTail(p *partial) {
	p.prev = r.tail
	p.next = nil
	if r.tail != nil {
		r.tail.next = p
	} else {
		r.head = p
	}
	r.tail = p
}

func (r *Reassembler) remove(p *partial) {
	if p.prev != nil {
		p.prev.next = p.next
	} else {
		r.head = p.next
	}
	if p.next != nil {
		p.next.prev = p.prev
	} else {
		r.tail = p.prev
	}
	p.prev, p.next = nil, nil
	delete(r.msgs, p.id)
	r.bytes -= len(p.buf)
}

// evict drops the oldest incomplete messages until under message and byte caps.
func (r *Reassembler) evict() {
	for r.head != nil && (len(r.msgs) > r.cap || r.bytes > r.maxBytes) {
		r.remove(r.head)
	}
}
