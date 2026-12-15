package api

import (
	"strings"
	"testing"
)

func TestBinaryProtocolErrors(t *testing.T) {
	writer := NewBinWriter()
	writer.WritePu16(-1)
	writer.WritePu64(-1)
	if err := writer.Error(); err == nil || !strings.Contains(err.Error(), "UInt16") {
		t.Fatalf("first writer error = %v", err)
	}

	reader := NewBinReader(strings.NewReader("\x03ab"))
	if got := reader.ReadString(); got != "" || reader.Error() == nil {
		t.Fatalf("truncated string = %q, error = %v", got, reader.Error())
	}
}
