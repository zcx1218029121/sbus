package dcu

import (
	"math"
	"sync/atomic"
)

// Sequence Sequence
type sequence struct {
	num uint32
}
// Next return Next Seq id
func (s *sequence) Next() uint32 {
	next := atomic.AddUint32(&s.num, 1)
	if next == math.MaxUint32 {
		if atomic.CompareAndSwapUint32(&s.num, next, 1) {
			return 1
		}
		return s.Next()
	}
	return next
}
// next uint16 
func (s *sequence) NextUint16() uint16 {
	next := atomic.AddUint32(&s.num, 1)
	if next == math.MaxUint16 {
		if atomic.CompareAndSwapUint32(&s.num, next, 1) {
			return 1
		}
		return s.NextUint16()
	}
	return uint16(next)
}
func (s *sequence) NextUint8() uint8 {
	next := atomic.AddUint32(&s.num, 1)
	if next == math.MaxUint8 {
		if atomic.CompareAndSwapUint32(&s.num, next, 1) {
			return 1
		}
		return s.NextUint8()
	}
	return uint8(next)
}

// Seq Seq 
var Seq = sequence{num: 1}