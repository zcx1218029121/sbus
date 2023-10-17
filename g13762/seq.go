package g13762

import (
	"math"
	"sync/atomic"
)

type sequence struct {
	num uint32
}

// Next return Next Seq id
func (s *sequence) Next() uint8 {
	next := atomic.AddUint32(&s.num, 1)
	if next == math.MaxUint8 {
		if atomic.CompareAndSwapUint32(&s.num, next, 1) {
			return 1
		}
		return s.Next()
	}
	return uint8(next)
}

// 获取实际的seq
func (s *sequence) Get() uint8 {
	return uint8(atomic.LoadUint32(&s.num))
}

var Seq = sequence{num: 0}
