package core

import (
	"testing"
	"trcb"
)

var b = NewBarriers()

func Test_Name(t *testing.T) {
	mock := &trcb.Model{ID: "1", Name: "1", Points: []trcb.Point{
		{ID: "1", Name: "1", Type: trcb.Uint16, Value: 1},
		{ID: "2", Name: "1", Type: trcb.Uint16, Value: 1},
	}}
	resp := b.Filter([]*trcb.Model{mock})

	if len(resp[0].Points) != 2 {
		t.Fatalf("exp 2 but got %d", len((resp[0].Points)))
	}
	newValue := &trcb.Model{ID: "1", Name: "1", Points: []trcb.Point{
		{ID: "1", Name: "1", Type: trcb.Uint16, Value: 2},
		{ID: "2", Name: "1", Type: trcb.Uint16, Value: 1},
	}}

	resp = b.Filter([]*trcb.Model{newValue})
	// 判断穿透长度
	if len(resp[0].Points) != 1 {
		t.Fatalf("exp 1 but got %d", len((resp[0].Points)))
	}
	if resp[0].Points[0].Value != 2 {
		t.Fatalf("exp 2 but got %f", resp[0].Points[0].Value)
	}
	otherModel := &trcb.Model{ID: "2", Name: "1", Points: []trcb.Point{
		{ID: "1", Name: "1", Type: trcb.Uint16, Value: 2},
		{ID: "2", Name: "1", Type: trcb.Uint16, Value: 1},
	}}
	resp = b.Filter([]*trcb.Model{otherModel})
	if len(resp[0].Points) != 2 {
		t.Fatalf("exp 2 but got %d", len((resp[0].Points)))
	}

}
