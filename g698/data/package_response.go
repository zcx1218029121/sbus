package data

//华云扩展协议 响应
import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*PackageResponse)(nil)
var _ Data = (*PackageResult)(nil)
var _ Data = (*PackageResponseNormal)(nil)
var _ Data = (*PackageResponseNormalList)(nil)

type PackageResponseNormalList struct {
	PIIDACD      PIIDACD
	ProtocolType Unsigned
	Sequence     Sequence
}

func (p PackageResponseNormalList) GetLen() int {
	return 2 + p.Sequence.GetLen()
}

func (p PackageResponseNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.PIIDACD)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &p.ProtocolType)
	if err != nil {
		return err
	}
	return p.Sequence.Encode(buffer)
}

func (p PackageResponseNormalList) GetChoice() choice.Choice {
	return choice.PackageResponseNormalList
}

type PackageResult struct {
	status Unsigned
	Data   Data
}
type PackageResponseNormal struct {
	PIIDACD       PIIDACD
	ProtocolType  Unsigned
	PackageResult PackageResult
}

func (p PackageResponseNormal) GetLen() int {
	return 2 + p.PackageResult.GetLen()
}

func (p PackageResponseNormal) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.PIIDACD)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &p.ProtocolType)
	if err != nil {
		return err
	}
	return p.PackageResult.Encode(buffer)
}

func (p PackageResponseNormal) GetChoice() choice.Choice {
	return choice.PackageResponseNormal
}

func (p PackageResult) GetLen() int {
	return 1 + p.Data.GetLen()
}

func (p PackageResult) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.status)
	if err != nil {
		return err
	}
	return p.Data.Encode(buffer)
}

func (p PackageResult) GetChoice() choice.Choice {
	return choice.Structure
}

type PackageResponse struct {
	Choice choice.Choice
	Data   Data
}

func (p PackageResponse) GetLen() int {
	return 1 + p.Data.GetLen()
}

func (p PackageResponse) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.Choice)
	if err != nil {
		return err
	}
	return p.Data.Encode(buffer)

}

func (p PackageResponse) GetChoice() choice.Choice {
	return p.Choice
}
func DecodePackageResult(buffer *bytes.Buffer) (*PackageResult, error) {
	packageResult := &PackageResult{}
	err := util.Read(buffer, &packageResult.status)
	if err != nil {
		return nil, err
	}
	var content Data
	switch packageResult.status {
	case 0:
		content, err = DecodeDar(buffer)
	case 1:
		content, err = DecodeVisibleString(buffer)
	}
	packageResult.Data = content
	return packageResult, err
}

func DecodePackageResponseNormal(buffer *bytes.Buffer) (*PackageResponseNormal, error) {
	packageResponseNormal := &PackageResponseNormal{}
	err := util.Read(buffer, &packageResponseNormal.PIIDACD)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &packageResponseNormal.ProtocolType)
	if err != nil {
		return nil, err
	}
	packageResult, err := DecodePackageResult(buffer)
	if err != nil {
		return nil, err
	}
	packageResponseNormal.PackageResult = *packageResult
	return packageResponseNormal, err

}
func DecodePackageResponse(buffer *bytes.Buffer) (*PackageResponse, error) {
	packageResponse := &PackageResponse{}
	err := util.Read(buffer, &packageResponse.Choice)
	if err != nil {
		return nil, err
	}
	var content Data
	switch packageResponse.Choice {
	case choice.PackageResponseNormal:
		content, err = DecodePackageResponseNormal(buffer)
	case choice.PackageResponseNormalList:
		content, err = DecodePackageResponseNormalList(buffer)
	}
	packageResponse.Data = content
	return packageResponse, err
}
func DecodePackageResponseNormalList(buffer *bytes.Buffer) (*PackageResponseNormalList, error) {
	packageResponseNormalList := &PackageResponseNormalList{}
	err := util.Read(buffer, &packageResponseNormalList.PIIDACD)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &packageResponseNormalList.ProtocolType)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodePackageResult(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	packageResponseNormalList.Sequence = *seq
	return packageResponseNormalList, err
}
