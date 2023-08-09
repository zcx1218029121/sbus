package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*PackageRequest)(nil)
var _ Data = (*PackageRequestNormal)(nil)
var _ Data = (*PackageRequestNormalList)(nil)

//PackageRequest 华云扩展协议请求
type PackageRequest struct {
	Choice choice.Choice
	Data   Data
}

func (p PackageRequest) GetLen() int {
	return 1 + p.Data.GetLen()
}

func (p PackageRequest) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.Choice)
	if err != nil {
		return err
	}
	return p.Data.Encode(buffer)
}

func (p PackageRequest) GetChoice() choice.Choice {
	return p.Choice
}

type PackageRequestNormal struct {
	PIID         PIID
	ProtocolType Unsigned
	Content      VisibleString
}

func (p PackageRequestNormal) GetLen() int {
	return 2 + p.Content.GetLen()
}

func (p PackageRequestNormal) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.PIID)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &p.ProtocolType)
	if err != nil {
		return err
	}
	return p.Content.Encode(buffer)
}

func (p PackageRequestNormal) GetChoice() choice.Choice {
	return choice.PackageRequestNormal
}
func DecodePackageRequestNormal(buffer *bytes.Buffer) (*PackageRequestNormal, error) {
	packageRequestNormal := &PackageRequestNormal{}
	err := util.Read(buffer, &packageRequestNormal.PIID)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &packageRequestNormal.ProtocolType)
	if err != nil {
		return nil, err
	}
	content, err := DecodeVisibleString(buffer)
	if err != nil {
		return nil, err
	}
	packageRequestNormal.Content = *content
	return packageRequestNormal, err
}
func DecodePackageRequest(buffer *bytes.Buffer) (*PackageRequest, error) {
	request := &PackageRequest{}

	err := util.Read(buffer, &request.Choice)
	if err != nil {
		return nil, err
	}
	var context Data
	switch request.Choice {
	case choice.PackageRequestNormal:
		context, err = DecodePackageRequestNormal(buffer)
	case choice.PackageRequestNormalList:
		context, err = DecodePackageRequestNormalList(buffer)
	}

	request.Data = context
	return request, nil
}

type PackageRequestNormalList struct {
	PIID         PIID
	ProtocolType Unsigned
	Sequence     Sequence
}

func (p PackageRequestNormalList) GetLen() int {
	return 2 + p.Sequence.GetLen()
}

func (p PackageRequestNormalList) Encode(buffer *bytes.Buffer) error {
	err := util.Write(buffer, &p.PIID)
	if err != nil {
		return err
	}
	err = util.Write(buffer, &p.ProtocolType)
	if err != nil {
		return err
	}
	return p.Sequence.Encode(buffer)
}

func (p PackageRequestNormalList) GetChoice() choice.Choice {
	return choice.PackageRequestNormalList
}
func DecodePackageRequestNormalList(buffer *bytes.Buffer) (*PackageRequestNormalList, error) {
	list := &PackageRequestNormalList{}
	err := util.Read(buffer, &list.PIID)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &list.ProtocolType)
	if err != nil {
		return nil, err
	}
	seq, err := DecodeSequence(func(buffer *bytes.Buffer) (Data, error) {
		return DecodeVisibleString(buffer)
	}, buffer)
	if err != nil {
		return nil, err
	}
	list.Sequence = *seq

	return list, err
}
