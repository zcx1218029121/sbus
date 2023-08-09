package data

import (
	"bytes"
	"time"
	"trcb/g698/choice"
	"trcb/g698/util"
)

var _ Data = (*DateTime)(nil)
var _ Data = (*DateTimeS)(nil)
var _ Data = (*Date)(nil)

//此处为时间相关的698 数据类型 包含
//DateTime  DateTimeS Date Time 四个结构体
//DateTime DateTime
type DateTime struct {
	Year         LongUnsigned
	Month        Unsigned
	DayOfMonth   Unsigned
	DayOfWeek    Unsigned
	Hour         Unsigned
	Minute       Unsigned
	Second       Unsigned
	Milliseconds LongUnsigned
}

func NewDataTime(time time.Time) *DateTime {
	return &DateTime{Year: LongUnsigned(time.Year()), Month: Unsigned(time.Month()), DayOfMonth: Unsigned(time.Day()), DayOfWeek: Unsigned(time.Weekday() - 1), Hour: Unsigned(time.Hour()), Minute: Unsigned(time.Minute()), Second: Unsigned(time.Second()), Milliseconds: LongUnsigned(time.UnixMilli())}
}
func (sf DateTime) GetChoice() choice.Choice {
	return choice.DateTime
}
func (sf DateTimeS) GetChoice() choice.Choice {
	return choice.DateTimeS
}
func (sf Date) GetChoice() choice.Choice {
	return choice.Date
}
func (sf Time698) GetChoice() choice.Choice {
	return choice.Time
}

func (sf DateTime) GetLen() int {
	return 10
}

func (sf DateTime) Encode(buffer *bytes.Buffer) error {
	var err error

	err = util.Write(buffer, sf.Year)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Month)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.DayOfMonth)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.DayOfWeek)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Hour)
	if err != nil {
		return err
	}

	err = util.Write(buffer, sf.Minute)
	if err != nil {
		return err
	}

	err = util.Write(buffer, sf.Second)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Milliseconds)
	return err

}

func DecodeDateTime(buffer *bytes.Buffer) (*DateTime, error) {
	var err error
	dt := &DateTime{}

	err = util.Read(buffer, &dt.Year)
	if err != nil {
		return nil, err
	}

	err = util.Read(buffer, &dt.Month)
	if err != nil {
		return nil, err
	}

	err = util.Read(buffer, &dt.DayOfMonth)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.DayOfWeek)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.Hour)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.Minute)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.Second)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.Milliseconds)
	if err != nil {
		return nil, err
	}

	return dt, nil
}

// DateTimeS dateTimeS
type DateTimeS struct {
	Year   LongUnsigned
	Month  Unsigned
	Day    Unsigned
	Hour   Unsigned
	Minute Unsigned
	Second Unsigned
}

func (sf DateTimeS) GetLen() int {
	return 7
}
func (sf DateTimeS) Encode(buffer *bytes.Buffer) error {
	var err error
	err = util.Write(buffer, sf.Year)
	if err != nil {
		return err
	}

	err = util.Write(buffer, sf.Year)
	if err != nil {
		return err
	}

	err = util.Write(buffer, sf.Month)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Day)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Hour)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Minute)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Second)
	if err != nil {
		return err
	}

	return err
}
func DecodeDateTimeS(buffer *bytes.Buffer) (*DateTimeS, error) {
	var err error
	dt := &DateTimeS{}
	err = util.Read(buffer, &dt.Year)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.Month)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.Day)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.Hour)
	if err != nil {
		return nil, err
	}

	err = util.Read(buffer, &dt.Minute)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &dt.Second)
	if err != nil {
		return nil, err
	}
	return dt, err
}

// Time698 代表的 698 的time 类型 避免和 go内置包重名
type Time698 struct {
	Hour   Unsigned
	Minute Unsigned
	Second Unsigned
}

func (sf Time698) GetLen() int {
	return 3
}
func (sf Time698) Encode(buffer *bytes.Buffer) error {
	var err error
	err = util.Write(buffer, sf.Hour)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Minute)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Second)
	if err != nil {
		return err
	}
	return err
}
func DecodeTime698(buffer *bytes.Buffer) (*Time698, error) {
	var err error
	t := &Time698{}
	err = util.Read(buffer, &t.Hour)
	if err != nil {
		return nil, err
	}

	err = util.Read(buffer, &t.Minute)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &t.Second)
	if err != nil {
		return nil, err
	}
	return t, err

}

// Date 698.45 date 类型
type Date struct {
	Year       LongUnsigned
	Month      Unsigned
	DayOfMonth Unsigned
	DayOfWeek  Unsigned
}

func (sf Date) GetLen() int {
	return 3 + 2
}
func (sf Date) Encode(buffer *bytes.Buffer) error {

	var err error
	err = util.Write(buffer, sf.Year)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.Month)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.DayOfMonth)
	if err != nil {
		return err
	}
	err = util.Write(buffer, sf.DayOfWeek)
	if err != nil {
		return err
	}

	return err

}
func DecodeDate(buffer *bytes.Buffer) (*Date, error) {
	var err error
	t := &Date{}
	err = util.Read(buffer, &t.Year)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &t.Month)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &t.DayOfMonth)
	if err != nil {
		return nil, err
	}
	err = util.Read(buffer, &t.DayOfWeek)
	if err != nil {
		return nil, err
	}
	return t, err
}
