package dcu

import "io"

type Packet interface {
	Decode(r io.Reader) error
	Encode(w io.Writer) error
}
