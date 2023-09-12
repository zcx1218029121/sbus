package g13762

import (
	"bytes"
	"encoding/hex"
	"io/ioutil"
	"testing"

	"github.com/zcx1218029121/go645"
)

func TestInfo(t *testing.T) {
	content := "0400a0320049"
	data, _ := hex.DecodeString(content)
	info := &InformationDomain{}
	info.Decode(bytes.NewBuffer(data))
	if !info.SalveModule() {
		t.Fatalf("通讯模块标识错误")
	}
	if info.Rate() != 50 {
		t.Fatalf("通讯速率计算错误 [%d]", info.Rate())
	}
	if info.RecByteSize != 160 {
		t.Fatalf("预计应答字节数错误 [%d]", info.Rate())
	}
}
func TestFrame(t *testing.T) {
	content := "010400a0320049"
	data, _ := hex.DecodeString(content)
	f := &Frame{}
	f.Decode(bytes.NewBuffer(data))
	info := f.InformationDomain
	if !info.SalveModule() {
		t.Fatalf("通讯模块标识错误")
	}
	if info.Rate() != 50 {
		t.Fatalf("通讯速率计算错误 [%d]", info.Rate())
	}
	if info.RecByteSize != 160 {
		t.Fatalf("预计应答字节数错误 [%d]", info.Rate())
	}
}
func TestFn(t *testing.T) {
	d := &dt{
		dt1: 1,
		dt2: 2,
	}
	if d.GetFn() != 17 {
		t.Fatalf("Fn 计算错误 [%d]", d.GetFn())
	}
	mdt := NewDt(17)
	if mdt.(*dt).dt1 != 1 {
		t.Fatalf("dt1 计算错误 [%d]", mdt.(*dt).dt1)
	}
	if mdt.(*dt).dt2 != 2 {
		t.Fatalf("dt2 计算错误 [%d]", mdt.(*dt).dt2)
	}

}
func TestRRRESP(t *testing.T) {
	content := "0200106892289500001368110434343938201600"
	data, _ := hex.DecodeString(content)
	f := &RoutReadResp{}
	f.Decode(bytes.NewBuffer(data))
}

func TestEncodeafn19fn2(t *testing.T) {
	file, err := ioutil.ReadFile("testdata/afn19fn2.txt")
	if err != nil {
		t.Fatalf(err.Error())
	}
	address, _ := hex.DecodeString("221200002075")
	for i, j := 0, len(address)-1; i < j; i, j = i+1, j-1 {
		address[i], address[j] = address[j], address[i]
	}
	bf := bytes.NewBuffer(make([]byte, 0))
	p := go645.ReadRequest(go645.NewAddress("221200002075", go645.LittleEndian), 0x02_FF_00_00)
	_ = p.Encode(bf)
	fn, pkt := NewRouteDataForwardReq(DLT645_2007, uint8(2), bf.Bytes())
	req := NewHPLCReqFrame(0x13, uint8(fn), NewInformationDomain(
		SalveModule(),
		RecByteSize(40),
		Rate(50),
	), pkt)

	data, err := hex.DecodeString(string(file))
	if err != nil {
		t.Fatalf(err.Error())
	}
	str := hex.EncodeToString(Pack(Marshal(req)))
	println(str)

	if !bytes.Equal(Pack(Marshal(req)), data) {
		t.Fatalf("err")
	}

}
