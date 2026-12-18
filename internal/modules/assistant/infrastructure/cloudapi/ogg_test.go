package cloudapi

import (
	"encoding/binary"
	"testing"
)

func oggPage(granule uint64) []byte {
	p := append([]byte("OggS"), 0, 4)
	p = binary.LittleEndian.AppendUint64(p, granule)
	return append(p, 1, 2, 3, 4)
}

// The length of a voice note is read from the last Ogg page (Meta does not report it, BOT7).
func TestOggSeconds(t *testing.T) {
	first, last := oggPage(48000), oggPage(48000*15/2) // 7.5 s
	data := append(append(append([]byte{}, first...), []byte("opus data")...), last...)
	if got := oggSeconds(data); got != 8 {
		t.Errorf("7.5 s = %d", got)
	}
	if got := oggSeconds(append(oggPage(48000*121), 0)); got != 121 {
		t.Errorf("121 s = %d", got)
	}
	for name, d := range map[string][]byte{
		"not ogg":   []byte("ID3 mp3 data"),
		"truncated": []byte("OggS\x00\x04\x01"),
		"zero":      oggPage(0),
		"unknown":   oggPage(^uint64(0)),
		"absurd":    oggPage(48000 * 3600 * 48),
	} {
		if got := oggSeconds(d); got != 0 {
			t.Errorf("%s = %d", name, got)
		}
	}
}
