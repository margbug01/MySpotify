package shazam

import (
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
)

// Encode is the signature as Shazam reads it: a header of 48 bytes, then
// the peaks of each band that has any, each peak as the passes since the
// band's last one, its magnitude and its frequency.
func (s *Signature) Encode() []byte {
	le := binary.LittleEndian
	b := make([]byte, 0, 56+s.Peaks()*5+64)
	b = le.AppendUint32(b, 0xcafe2580) // magic
	b = le.AppendUint32(b, 0)          // CRC-32 of what follows it, below
	b = le.AppendUint32(b, 0)          // the size after the header, below
	b = le.AppendUint32(b, 0x94119c00) // magic
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, 3<<27) // the sample rate, 3 for 16 kHz
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, 0)
	b = le.AppendUint32(b, s.Samples+uint32(float32(SampleRate)*0.24))
	b = le.AppendUint32(b, 15<<19+0x40000)
	b = le.AppendUint32(b, 0x40000000)
	b = le.AppendUint32(b, 0) // the size after the header again, below
	for band, peaks := range s.Bands {
		if len(peaks) == 0 {
			continue
		}
		var p []byte
		var pass uint32
		for _, pk := range peaks {
			if pk.Pass-pass >= 255 {
				p = append(p, 0xff)
				p = le.AppendUint32(p, pk.Pass)
				pass = pk.Pass
			}
			p = append(p, byte(pk.Pass-pass))
			p = le.AppendUint16(p, pk.Magnitude)
			p = le.AppendUint16(p, pk.Bin)
			pass = pk.Pass
		}
		b = le.AppendUint32(b, 0x60030040+uint32(band))
		b = le.AppendUint32(b, uint32(len(p)))
		b = append(b, p...)
		b = append(b, make([]byte, (4-len(p)%4)%4)...)
	}
	le.PutUint32(b[8:], uint32(len(b)-48))
	le.PutUint32(b[52:], uint32(len(b)-48))
	le.PutUint32(b[4:], crc32.ChecksumIEEE(b[8:]))
	return b
}

// URI is the signature as a data URI, as a request to Shazam carries it.
func (s *Signature) URI() string {
	return "data:audio/vnd.shazam.sig;base64," + base64.StdEncoding.EncodeToString(s.Encode())
}
