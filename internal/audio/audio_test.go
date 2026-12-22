package audio

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestBuiltinWAVsValid(t *testing.T) {
	for _, name := range []string{"start", "break", "complete", "overtime", "start.wav"} {
		data, ok := BuiltinWAV(name)
		if !ok {
			t.Fatalf("BuiltinWAV(%q) returned false", name)
		}
		if len(data) <= 44 {
			t.Fatalf("BuiltinWAV(%q) too short: %d", name, len(data))
		}
		if !bytes.Equal(data[0:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WAVE")) {
			t.Fatalf("BuiltinWAV(%q) invalid RIFF/WAVE header", name)
		}
		dataSize := binary.LittleEndian.Uint32(data[40:44])
		if int(dataSize) != len(data)-44 {
			t.Fatalf("BuiltinWAV(%q) data chunk size mismatch: header=%d actual=%d", name, dataSize, len(data)-44)
		}
	}
	if _, ok := BuiltinWAV("nonexistent"); ok {
		t.Fatalf("expected BuiltinWAV(nonexistent) to return false")
	}
}
