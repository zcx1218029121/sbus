package g698

import (
	"bytes"
	"encoding/hex"
	"log"
	"testing"

	"github.com/albenik/bcd"
)

//测试数据长度
func TestLen(t *testing.T) {

	

}
func TestControl(t *testing.T) {
	data := []byte{0x43}
	c, _ := DecodeControl(bytes.NewBuffer(data))

	if c.HasNext {
		t.Fatal("分Frame 错误")
	}
	
}

//Sa地址测试
func Test_Sa(t *testing.T) {
	data := []byte{0x05, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00}
	sa, err := DecodeSA(bytes.NewBuffer(data))
	if err != nil {
		t.Fail()
		return
	}
	if sa.AddressLen+1 != 6 {
		t.Fatal("地址域长度错误")
	}
	if bcd.ToUint64(sa.bcdAddress) != 0 {
		t.Fatal("bcd码计算错误")
	}

}

//Address 测试
func Test_Address(t *testing.T) {
	data := []byte{0x05, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10}
	address, err := DecodeAddress(bytes.NewBuffer(data))
	if err != nil {
		t.Fatal(err.Error())
		return
	}

	if address.ca != 0x10 {
		t.Fatal("ca 解析错误")
	}
}

func Test_LinkApdu(t *testing.T) {
	// exp
	f, err := DecodeFrame(HEX2Buffer("685f00430309637418100918050322601203000707e603110e000007e603110e010001003c030107050100099785510400202a020000604202000060410200015002020006200a020120000201001002012001040020040201200102010047fc16"))
	if err != nil {
		log.Print(err.Error())
	}

	print(f.framingWapper.GetChoice())

}
func HEX2Buffer(data string) *bytes.Buffer {
	ds, _ := hex.DecodeString(data)
	ds = ds[3 : len(ds)-1]
	return bytes.NewBuffer(ds)
}
func Test_Control(t *testing.T) {
	c := NewControl(SReq, true, ControlLink)
	print(c.ChangeDirection(DReq).data)
}
