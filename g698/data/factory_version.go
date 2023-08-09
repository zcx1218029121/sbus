package data

import (
	"bytes"
	"fmt"
	"trcb/g698/choice"
)

var _ Data = (*FactoryVersion)(nil)

type FactoryVersion struct {
	//4 VisibleString
	OemId VisibleString
	//4 VisibleString
	SoftwareVersion VisibleString
	//6 VisibleString
	SoftwareDate VisibleString
	//4 VisibleString
	HardwareVersion VisibleString
	//6 VisibleString hardware_date
	HardwareDate VisibleString
	//8 VisibleString
	OemExtend VisibleString
}

func NewFactoryVersion(OemId string, softwareVersion string, softwareDate string, hardwareVersion string, hardwareDate string, OemExtend string) *FactoryVersion {
	oi := []byte(OemId)
	if len(oi) != 4 {
		panic(fmt.Sprintf("SoftwareVersion len should 4 but %d", len(oi)))
	}

	sv := []byte(softwareVersion)
	if len(sv) != 4 {
		panic(fmt.Sprintf("SoftwareVersion len should 4 but %d", len(sv)))
	}
	sd := []byte(softwareDate)
	if len(sd) != 6 {
		panic(fmt.Sprintf("softwareDate len should 6 but %d", len(sv)))
	}
	hv := []byte(hardwareVersion)
	if len(hv) != 4 {
		panic(fmt.Sprintf("hardwareVersion len should 6 but %d", len(hv)))
	}

	hd := []byte(hardwareDate)
	if len(hd) != 6 {
		panic(fmt.Sprintf("hardwareDate len should 6 but %d", len(hd)))
	}
	oe := []byte(OemExtend)
	if len(hd) != 8 {
		panic(fmt.Sprintf("hardwareDate len should 8 but %d", len(oe)))
	}
	return &FactoryVersion{
		OemId:           *NewVisibleString(oi, 0),
		SoftwareVersion: *NewVisibleString(sv, 0),
		SoftwareDate:    *NewVisibleString(sd, 0),
		HardwareVersion: *NewVisibleString(hv, 0),
		HardwareDate:    *NewVisibleString(hd, 0),
		OemExtend:       *NewVisibleString(oe, 0),
	}
}

func (f FactoryVersion) GetLen() int {
	return 4 + 4 + 6 + 4 + 6 + 8
}

func (f FactoryVersion) Encode(buffer *bytes.Buffer) error {
	err := f.OemId.Encode(buffer)
	if err != nil {
		return err
	}
	err = f.SoftwareVersion.Encode(buffer)
	if err != nil {
		return err
	}
	err = f.SoftwareDate.Encode(buffer)
	if err != nil {
		return err
	}
	err = f.HardwareVersion.Encode(buffer)
	if err != nil {
		return err
	}
	err = f.HardwareDate.Encode(buffer)
	if err != nil {
		return err
	}
	return f.OemExtend.Encode(buffer)
}

func (f FactoryVersion) GetChoice() choice.Choice {
	return choice.Structure
}
func DecodeFactoryVersion(bf *bytes.Buffer) (*FactoryVersion, error) {
	oemId, err := DecodeVisibleStringWithFixLen(bf, 4)
	if err != nil {
		return nil, err
	}
	sv, err := DecodeVisibleStringWithFixLen(bf, 4)
	if err != nil {
		return nil, err
	}
	swd, err := DecodeVisibleStringWithFixLen(bf, 6)
	if err != nil {
		return nil, err
	}
	hwv, err := DecodeVisibleStringWithFixLen(bf, 4)
	if err != nil {
		return nil, err
	}
	hwd, err := DecodeVisibleStringWithFixLen(bf, 6)
	if err != nil {
		return nil, err
	}
	oe, err := DecodeVisibleStringWithFixLen(bf, 8)
	if err != nil {
		return nil, err
	}

	return &FactoryVersion{OemId: *oemId, SoftwareVersion: *sv, SoftwareDate: *swd, HardwareVersion: *hwv, HardwareDate: *hwd, OemExtend: *oe}, err

}
