// mbsim 是一个虚拟串口 Modbus RTU 从站，用于在没有硬件时冒烟测试采集链路。
//
// 它在 macOS/Linux 上创建一个伪终端（PTY），把从设备路径打印出来，
// 然后在该路径上扮演一个 Modbus 从站：
//
//	功能码 0x03 / 0x04  读保持/输入寄存器
//	功能码 0x06         写单个寄存器
//
// 寄存器初值固定为 1000+i，便于断言。
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func main() {
	var (
		pathFile = flag.String("pathfile", "", "把虚拟串口路径写入该文件")
		slaveID  = flag.Int("slave", 1, "响应哪个从站地址")
	)
	flag.Parse()

	master, slavePath, err := openPTY()
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建虚拟串口失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("虚拟串口已就绪: %s (从站 %d)\n", slavePath, *slaveID)
	if *pathFile != "" {
		if err := os.WriteFile(*pathFile, []byte(slavePath), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "写入路径文件失败: %v\n", err)
			os.Exit(1)
		}
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; os.Exit(0) }()

	if err := serve(master, byte(*slaveID)); err != nil {
		fmt.Fprintf(os.Stderr, "服务失败: %v\n", err)
		os.Exit(1)
	}
}

func serve(master *os.File, slave byte) error {
	regs := make([]uint16, 512)
	for i := range regs {
		regs[i] = uint16(1000 + i)
	}

	buf := make([]byte, 512)
	for {
		n, err := master.Read(buf)
		if err != nil {
			// 没有从设备打开时 master 读会返回 EIO，等一会儿再试
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if n < 4 {
			continue
		}
		if resp := handle(buf[:n], slave, regs); resp != nil {
			if _, err := master.Write(resp); err != nil {
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
}

func handle(req []byte, slave byte, regs []uint16) []byte {
	if req[0] != slave {
		return nil
	}
	fn := req[1]

	switch fn {
	case 0x03, 0x04: // 读保持 / 输入寄存器
		if len(req) < 8 {
			return nil
		}
		addr := binary.BigEndian.Uint16(req[2:4])
		qty := binary.BigEndian.Uint16(req[4:6])
		if qty == 0 || qty > 125 {
			return exception(slave, fn, 0x03)
		}
		data := make([]byte, int(qty)*2)
		for i := 0; i < int(qty); i++ {
			v := regs[(int(addr)+i)%len(regs)]
			binary.BigEndian.PutUint16(data[i*2:], v)
		}
		out := []byte{slave, fn, byte(len(data))}
		return withCRC(append(out, data...))

	case 0x06: // 写单个寄存器
		if len(req) < 8 {
			return nil
		}
		addr := binary.BigEndian.Uint16(req[2:4])
		regs[int(addr)%len(regs)] = binary.BigEndian.Uint16(req[4:6])
		return withCRC(append([]byte{slave, fn}, req[2:6]...))
	}

	return exception(slave, fn, 0x01)
}

func exception(slave, fn, code byte) []byte {
	return withCRC([]byte{slave, fn | 0x80, code})
}

func withCRC(b []byte) []byte {
	c := crc16(b)
	return append(b, byte(c), byte(c>>8))
}

// crc16 Modbus：多项式 0xA001，初值 0xFFFF
func crc16(b []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, v := range b {
		crc ^= uint16(v)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// ---- PTY ----

func openPTY() (*os.File, string, error) {
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", fmt.Errorf("打开 /dev/ptmx: %w", err)
	}

	if err := ioctl(fd, unix.TIOCPTYGRANT, 0); err != nil {
		unix.Close(fd)
		return nil, "", fmt.Errorf("grantpt: %w", err)
	}
	if err := ioctl(fd, unix.TIOCPTYUNLK, 0); err != nil {
		unix.Close(fd)
		return nil, "", fmt.Errorf("unlockpt: %w", err)
	}

	var name [128]byte
	if err := ioctl(fd, unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))); err != nil {
		unix.Close(fd)
		return nil, "", fmt.Errorf("ptsname: %w", err)
	}
	path := string(name[:bytes.IndexByte(name[:], 0)])

	return os.NewFile(uintptr(fd), path), path, nil
}

func ioctl(fd int, req, arg uintptr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, arg)
	if errno != 0 {
		return errno
	}
	return nil
}
