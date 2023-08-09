package util

import "encoding/hex"

func DumpHex(buffer []byte) string {
	// number := uint(8)
	// var i, j, size uint
	// out := strings.Builder{}
	// out.WriteString("\n")
	// out.WriteString("---------------------------------------------\n")
	// out.WriteString("        :  01 02 03 04 05 06 07 08   ....... \n")
	// out.WriteString("---------------------------------------------\n")
	// size = uint(len(buffer))
	// for i = 0; i < size; i += number {
	// 	row := strings.Builder{}
	// 	if i == 0 {

	// 	}

	// 	for j = 0; j < number; j++ {
	// 		if j%8 == 0 {
	// 			row.WriteString(" ")
	// 		}
	// 		if i+j < size {
	// 			row.WriteString(fmt.Sprintf("%02X ", buffer[i+j]))
	// 		} else {
	// 			row.WriteString("   ")
	// 		}
	// 	}
	// 	row.WriteString(" ")

	// 	for j = 0; j < number; j++ {
	// 		if i+j < size {
	// 			if buffer[i+j]-' ' < 127-' ' {
	// 				row.WriteString(string(buffer[i+j]))
	// 			} else {
	// 				row.WriteString(".")
	// 			}

	// 		}
	// 	}
	// 	out.WriteString(fmt.Sprintf("%08X: %s  \n", i, row.String()))
	// }
	// out.WriteString("---------------------------------------------\n")
	return hex.EncodeToString(buffer)
}
func Banner() string {
	return "\n  _____   __ ___   ___  \n / ____| / // _ \\ / _ \\ \n| |  __ / /| (_) | (_) |\n| | |_ | '_ \\__, |> _ < \n| |__| | (_) |/ /| (_) |\n \\_____|\\___//_/  \\___/ \n                        "
}
