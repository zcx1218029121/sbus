package decoder

import (
	"bufio"
	"encoding/binary"
	"errors"
	"net"
	"trcb"
)

var _ trcb.Conn = (*LengthFieldBasedConn)(nil)

var ErrOverMax = errors.New("over max len")

type PrefixConn struct {
	trcb.Conn
	Start byte
}

func (p *PrefixConn) ReadFrame() (trcb.Frame, error) {
	// peek 直到返回的值为开始字符
	preLen := 0
	for {
		pdata, err := p.GetRd().Peek(1 + preLen)
		if err != nil {
			return nil, err
		}
		if pdata[len(pdata)-1] == p.Start {
			break
		} else {
			// 对长度进行 ++
			preLen += 1
		}
	}
	// 读取前导词
	_, err := p.GetRd().Read(make([]byte, preLen))
	if err != nil {
		return nil, err
	}
	return p.Conn.ReadFrame()
}

// ! 基于长度域的拆包器
type LengthFieldBasedConn struct {
	net.Conn
	rd *bufio.Reader
	wr *bufio.Writer
	//指定长度字段的偏移量，
	//也就是长度字段在整个数据包中位于哪个位置，以字节为单位。
	//例如，如果长度字段是包头的第3个字节，则偏移量应该是2
	lengthFieldOffset uint64
	//指定最大的帧长度。如果超出此长度，则抛出一个异常并丢弃该帧。。
	maxFrameLength uint64
	//指定从长度字段指示的长度中需要添加或减去的额外字节数。例如，如果数据包总长度是包含长度字段本身的，则长度调整值应该为负的长度字段长度
	lengthAdjustment int64
	//指定跳过多少字节才能开始解码有效数据。例如，可以设置为长度字段自己的长度，因为在得到长度后，它不再需要被解码。
	initialBytesToStrip uint64
	//长度域长度 当位数为 3,5,6,7的时候会向上取整
	lengthFieldLength uint64
	// 长度域大小端
	byteOrder binary.ByteOrder
}

// GetRd implements trcb.Conn.
func (c *LengthFieldBasedConn) GetRd() *bufio.Reader {
	return c.rd
}

func NewLengthFieldBasedConn(conn net.Conn,
	lengthFieldOffset uint64,
	maxFrameLength uint64,
	lengthFieldLength uint64,
	lengthAdjustment int64,
	initialBytesToStrip uint64,
	byteOrder binary.ByteOrder) trcb.Conn {
	return &LengthFieldBasedConn{
		Conn:                conn,
		lengthFieldOffset:   lengthFieldOffset,
		maxFrameLength:      maxFrameLength,
		lengthAdjustment:    lengthAdjustment,
		initialBytesToStrip: initialBytesToStrip,
		lengthFieldLength:   lengthFieldLength,
		byteOrder:           byteOrder,
		rd:                  bufio.NewReaderSize(conn, 4096),
		wr:                  bufio.NewWriterSize(conn, 1024),
	}
}
func NewLengthFieldBasedConnWithRW(conn net.Conn,
	lengthFieldOffset uint64,
	maxFrameLength uint64,
	lengthFieldLength uint64,
	lengthAdjustment int64,
	initialBytesToStrip uint64,
	byteOrder binary.ByteOrder, rd *bufio.Reader, wr *bufio.Writer) trcb.Conn {
	return &LengthFieldBasedConn{
		Conn:                conn,
		lengthFieldOffset:   lengthFieldOffset,
		maxFrameLength:      maxFrameLength,
		lengthAdjustment:    lengthAdjustment,
		initialBytesToStrip: initialBytesToStrip,
		lengthFieldLength:   lengthFieldLength,
		byteOrder:           byteOrder,
		rd:                  rd,
		wr:                  wr,
	}
}

// Flush implements zim.Conn
func (c *LengthFieldBasedConn) Flush() error {

	return c.wr.Flush()
}

// ReadFrame implements zim.Conn
func (c *LengthFieldBasedConn) ReadFrame() (trcb.Frame, error) {
	var frame []byte
	// 跳过指定长度
	var offset = make([]byte, c.lengthFieldOffset)
	_, err := c.rd.Read(offset)
	if err != nil {
		return nil, err
	}
	var lenFiled = make([]byte, c.lengthFieldLength)
	_, err = c.rd.Read(lenFiled)
	if err != nil {
		return nil, err
	}
	// 对长度域进行对齐
	var payload []byte
	switch c.lengthFieldLength {
	case 1:
		{
			var actLen = int64(uint8(lenFiled[0])) + c.lengthAdjustment
			if actLen < 0 {
				return nil, ErrOverMax
			}
			if actLen > int64(c.maxFrameLength) {
				return nil, ErrOverMax
			}
			payload = make([]byte, actLen)
			_, err := c.rd.Read(payload)
			if err != nil {
				return nil, err
			}

		}
	case 2:
		{
			var actLen = int64(c.byteOrder.Uint16(lenFiled)) + c.lengthAdjustment
			if actLen < 0 {
				return nil, ErrOverMax
			}
			if actLen > int64(c.maxFrameLength) {
				return nil, ErrOverMax
			}
			payload = make([]byte, actLen)
			_, err := c.rd.Read(payload)
			if err != nil {
				return nil, err
			}
		}
	case 3, 4:
		{
			var expLenFiled = alignment(c.byteOrder, lenFiled, 4)
			var actLen = int64(c.byteOrder.Uint32(expLenFiled)) + c.lengthAdjustment
			if actLen < 0 {
				return nil, ErrOverMax
			}
			if actLen > int64(c.maxFrameLength) {
				return nil, ErrOverMax
			}
			payload = make([]byte, actLen)
				_, err := c.rd.Read(payload)
			if err != nil {
				return nil, err 
			}

		}
	case 5, 6, 7, 8:
		{

			var expLenFiled = alignment(c.byteOrder, lenFiled, 8)
			var actLen = int64(c.byteOrder.Uint64(expLenFiled)) + c.lengthAdjustment
			if actLen < 0 {
				return nil, ErrOverMax
			}
			if actLen > int64(c.maxFrameLength) {
				return nil, ErrOverMax
			}
			payload = make([]byte, actLen)
			_, err := c.rd.Read(payload)
			if err != nil {
				return nil, err
			}
		}
	}
	frame = append(frame, offset...)
	frame = append(frame, lenFiled...)
	frame = append(frame, payload...)
	return &Frame{Payload: frame[c.initialBytesToStrip:]}, nil
}

// 补0对齐数据长度
func alignment(order binary.ByteOrder, lenFiled []byte, exp uint64) []byte {

	if len(lenFiled) == int(exp) {
		return lenFiled
	}

	if len(lenFiled) > int(exp) {
		return lenFiled[:exp]
	}
	//大端前面补0
	var dst = make([]byte, exp)
	// 小端后面补0
	if order == binary.LittleEndian {
		copy(dst, lenFiled)
		return dst
	}
	// 大端前面补0
	copy(dst[len(dst)-len(lenFiled):], lenFiled)
	return dst
}

// WriteFrame implements zim.Conn
func (c *LengthFieldBasedConn) WriteFrame(payload []byte) error {
	//  屏蔽 除了 OpBinary 之外的操作

	_, err := c.Write(payload)
	return err
}
