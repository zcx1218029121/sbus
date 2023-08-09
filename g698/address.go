package g698

import (
	"bytes"
	"encoding/binary"
	"trcb/g698/util"

	"github.com/albenik/bcd"
)

const mask = 0b1111

type AddressType byte

const (
	Single   AddressType = 0b0
	Wildcard AddressType = 0b01_00_00_00
	Radio    AddressType = 0b11_00_00_00
)

type Address struct {
	sa SA
	ca byte
}

func NewAddress(ca byte, addressType AddressType, bcdAddress []byte) *Address {
	return &Address{ca: ca, sa: *NewSa(addressType, bcdAddress)}
}
func NewSa(addressType AddressType, bcdAddress []byte) *SA {

	var id byte
	id = id | byte(addressType)
	id = id | byte(len(bcdAddress)-1)
	return &SA{id: id, bcdAddress: bcdAddress}

}

func (sf Address) GetSA() SA {
	return sf.sa
}
func (sf Address) GetCa() byte {
	return sf.ca
}

func (sf Address) Encode(buffer *bytes.Buffer) error {
	var err error
	err = sf.sa.Encode(buffer)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.ca)
	if err != nil {
		return err
	}

	return err
}
func (sf Address) GetLen() int {
	return 1 + sf.sa.GetLen()
}

type SA struct {
	//地址的特征值
	AddressLen byte
	id         byte

	//BCD address
	bcdAddress []byte
}

func (sf SA) GetAddressUint64() uint64 {
	return bcd.ToUint64(sf.bcdAddress)
}
func (sf SA) GetLogic() byte {
	return sf.id >> 3
}

func (sf SA) Encode(buffer *bytes.Buffer) error {
	var err error
	err = buffer.WriteByte(sf.id)
	if err != nil {
		return err
	}
	//err = buffer.WriteByte(sf.extAddress)
	//if err != nil {
	//	return err
	//}

	err = util.Write(buffer, sf.bcdAddress)
	if err != nil {
		return err
	}
	return err

}
func (sf SA) GetLen() int {
	return 1 + len(sf.bcdAddress)
}
func DecodeSA(buffer *bytes.Buffer) (*SA, error) {
	var err error
	sa := &SA{}
	err = binary.Read(buffer, binary.LittleEndian, &sa.id)
	if err != nil {
		return nil, err
	}
	l := sa.id & mask
	sa.AddressLen = l
	sa.bcdAddress = make([]byte, l+1)

	//err = binary.Read(buffer, binary.LittleEndian, &sa.extAddress)
	//if err != nil {
	//	return nil, err
	//}
	err = binary.Read(buffer, binary.LittleEndian, &sa.bcdAddress)
	if err != nil {
		return nil, err
	}
	return sa, nil
}
func DecodeAddress(buffer *bytes.Buffer) (*Address, error) {
	var err error
	var ca byte
	sa, err := DecodeSA(buffer)
	if err != nil {
		return nil, err
	}

	err = binary.Read(buffer, binary.LittleEndian, &ca)
	if err != nil {
		return nil, err
	}

	return &Address{sa: *sa, ca: ca}, nil
}
