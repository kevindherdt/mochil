package transcode

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
)

// Frame timelines in fragmented MP4.
//
// When ffmpeg is told to seek (`-ss N`) and write fMP4 HLS, it starts the segment timeline at zero: the first segment of the
// new encode carries baseMediaDecodeTime 0 even though it belongs at N seconds of the track. The synthetic manifest this
// package builds still declares it at N seconds, so a player that seeks gets a segment whose internal clock disagrees with the
// playlist and stalls or drops audio at the seek point. No ffmpeg flag fixes it for fMP4 (-output_ts_offset, -copyts and
// -itsoffset all still emit tfdt 0), so the timestamp is corrected here, once, as the segment lands.

// FragmentTimescale reads the media timescale from an fMP4 init segment (moov → trak → mdia → mdhd). Zero means the file is
// not fMP4, or carries no mdhd this parser understands.
func FragmentTimescale(init []byte) uint32 {
	mdhd := firstBody(firstBody(firstBody(firstBody(init, "moov"), "trak"), "mdia"), "mdhd")
	if mdhd == nil {
		return 0
	}
	timescale, _ := mdhdTimescale(mdhd)
	return timescale
}

// firstBody returns the body of the first box of this kind at the top level of data, or nil.
func firstBody(data []byte, kind string) []byte {
	for _, candidate := range boxes(data) {
		if candidate.kind == kind {
			return data[candidate.from+candidate.header : candidate.to]
		}
	}
	return nil
}

func mdhdTimescale(body []byte) (uint32, bool) {
	if len(body) < 4 {
		return 0, false
	}
	version := body[0]
	// version and flags, then creation and modification times: four bytes each at version 0, eight at version 1.
	at := 4
	if version == 1 {
		at = 4 + 8 + 8
	} else {
		at = 4 + 4 + 4
	}
	if len(body) < at+4 {
		return 0, false
	}
	return binary.BigEndian.Uint32(body[at : at+4]), true
}

// ShiftFragmentTimeline adds offsetTicks to every tfdt in a fragment and reports whether anything changed. A fragment without
// a tfdt (an MPEG-TS segment, or a fragment that already carries the right time) is returned untouched.
func ShiftFragmentTimeline(segment []byte, offsetTicks uint64) ([]byte, bool) {
	shifted := false
	var walk func(data []byte, offset int)
	walk = func(data []byte, offset int) {
		for _, box := range boxes(data) {
			switch box.kind {
			case "moof", "traf":
				// Into the body, not the box: slicing from box.from would hand the walker the parent header again and
				// recurse on itself forever.
				walk(data[box.from+box.header:box.to], offset+box.from+box.header)
			case "tfdt":
				body := data[box.from+box.header : box.to]
				if len(body) < 4 {
					continue
				}
				version := body[0]
				if version == 0 && len(body) >= 8 {
					value := binary.BigEndian.Uint32(body[4:8])
					binary.BigEndian.PutUint32(segment[offset+box.from+box.header+4:], value+uint32(offsetTicks))
					shifted = true
				} else if version == 1 && len(body) >= 12 {
					value := binary.BigEndian.Uint64(body[4:12])
					binary.BigEndian.PutUint64(segment[offset+box.from+box.header+4:], value+offsetTicks)
					shifted = true
				}
			}
		}
	}
	walk(segment, 0)
	return segment, shifted
}

type box struct {
	kind   string
	from   int // first byte of the box, sibling-relative
	to     int // one past the box, sibling-relative
	header int // bytes before the body (8, or 16 for a 64-bit size)
}

// boxes lists the top-level boxes of data. A truncated or malformed tail simply ends the walk: a partial segment is not worth
// failing a playback over, and the caller only needs what is readable.
func boxes(data []byte) []box {
	var out []box
	at := 0
	for at+8 <= len(data) {
		size := int(binary.BigEndian.Uint32(data[at : at+4]))
		kind := string(data[at+4 : at+8])
		header := 8
		switch size {
		case 0:
			size = len(data) - at
		case 1:
			if at+16 > len(data) {
				return out
			}
			size = int(binary.BigEndian.Uint64(data[at+8 : at+16]))
			header = 16
		}
		if size < header || at+size > len(data) {
			return out
		}
		out = append(out, box{kind: kind, from: at, to: at + size, header: header})
		at += size
	}
	return out
}

// shiftSegmentFile rewrites one segment in place through a temporary, so a reader never sees half a timestamp fix.
func shiftSegmentFile(path string, offsetTicks uint64) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	shifted, changed := ShiftFragmentTimeline(data, offsetTicks)
	if !changed {
		return nil
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".tfdt-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if _, err = temporary.Write(shifted); err != nil {
		temporary.Close()
		return err
	}
	if err = temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err = temporary.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// errNoTimescale reports an init segment this package cannot read; callers treat it as "nothing to shift".
var errNoTimescale = errors.New("no fMP4 timescale in the init segment")
