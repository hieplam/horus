package generate

import (
	"encoding/binary"
	"errors"
)

// flacSeconds gives the length of a FLAC file in seconds. The first block of
// a FLAC file, STREAMINFO, holds the sample rate and the count of the samples,
// so the length needs no decoder. A file with no such block, or with an
// unknown count (0), is an error.
func flacSeconds(data []byte) (float64, error) {
	const head = 4 + 4 // "fLaC", then the type and the size of the first block
	const info = 34    // the size of STREAMINFO
	if len(data) < head+info || string(data[:4]) != "fLaC" || data[4]&0x7f != 0 {
		return 0, errors.New("the file is not a FLAC file")
	}
	// After 10 bytes of block sizes: 20 bits of sample rate, 3 of channels,
	// 5 of bits for each sample, 36 of samples.
	bits := binary.BigEndian.Uint64(data[head+10:])
	rate, samples := bits>>44, bits&(1<<36-1)
	if rate == 0 || samples == 0 {
		return 0, errors.New("the FLAC file does not say its length")
	}
	return float64(samples) / float64(rate), nil
}
