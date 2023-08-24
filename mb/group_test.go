package mb

import (
	"testing"
	"trcb"
)

func Test_group(t *testing.T) {
	result := groups([]trcb.Point{
		{Address: "1!400001"},

		{Address: "2!300001"},
		{Address: "2!300002"},
		{Address: "2!300003"},
		{Address: "2!300005"},
		{Address: "2!300006"},
		{Address: "2!300007"},

		{Address: "2!400001"},
		{Address: "2!1"},
	})
	if result[Ident{slaveId: 1, fun: FuncCodeReadHoldingRegisters}][0].start != 0 {
		t.Fail()
	}
	if result[Ident{slaveId: 2, fun: FuncCodeReadInputRegisters}][1].Mp[0].offset != 4 {
		t.Fatalf("got %d exp %d ", result[Ident{slaveId: 2, fun: FuncCodeReadInputRegisters}][1].Mp[0].offset, 4)
	}
	if result[Ident{slaveId: 2, fun: FuncCodeReadInputRegisters}][1].start != 4 {
		t.Fatalf("got %d exp %d ", result[Ident{slaveId: 2, fun: FuncCodeReadInputRegisters}][1].start, 4)
	}
	if result[Ident{slaveId: 2, fun: FuncCodeReadCoils}][0].start != 0 {
		t.Fatalf("got %d exp %d ", result[Ident{slaveId: 2, fun: FuncCodeReadInputRegisters}][1].start, 4)
	}

}
