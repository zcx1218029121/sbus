package data

import (
	"bytes"
	"trcb/g698/choice"
	"trcb/g698/util"
)

type ConnectMechanismInfo struct {
	Choice choice.Choice
	Data   Data
}

type PasswordSecurity struct {
	VisibleString VisibleString
}

type SymmetrySecurity struct {
	CipherText1 OctetString
	Signature1  OctetString
}
type SignatureSecurity struct {
	CipherText2 OctetString
	Signature2  OctetString
}

// decode and encode

func DecodeConnectMechanismInfo(bf *bytes.Buffer) error {
	var err error
	var choice choice.Choice

	err = util.Read(bf, &choice)
	return err
}
func DecodePasswordSecurity(bf *bytes.Buffer) (*PasswordSecurity, error) {
	str, err := DecodeVisibleString(bf)
	if err != nil {
		return nil, err
	}
	return &PasswordSecurity{VisibleString: *str}, nil
}
func DecodeSymmetrySecurity(bf *bytes.Buffer) (*SignatureSecurity, error) {
	cipherText1, err := DecodeOctetString(bf)
	if err != nil {
		return nil, err
	}

	s, err := DecodeOctetString(bf)
	if err != nil {
		return nil, err
	}
	return &SignatureSecurity{*cipherText1, *s}, nil

}
