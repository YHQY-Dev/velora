package asf

import (
	"encoding/binary"
	"fmt"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

// errUnsupported indicates a container or packet layout the reader cannot handle.
var errUnsupported = fault.Feature("unsupported ASF format")

func invalid(format string, args ...any) error { return fault.Invalid(fmt.Sprintf(format, args...)) }

// signature is the ASF header Object identifier in wire order.
const signature = "\x30\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c"

// ASF Specification 01.20.05, sections 3, 5, 9.1 and 10.
const (
	asfDataGUID         = "\x36\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c"
	asfContentGUID      = "\x33\x26\xb2\x75\x8e\x66\xcf\x11\xa6\xd9\x00\xaa\x00\x62\xce\x6c"
	asfFileGUID         = "\xa1\xdc\xab\x8c\x47\xa9\xcf\x11\x8e\xe4\x00\xc0\x0c\x20\x53\x65"
	asfStreamGUID       = "\x91\x07\xdc\xb7\xb7\xa9\xcf\x11\x8e\xe6\x00\xc0\x0c\x20\x53\x65"
	asfAudioGUID        = "\x40\x9e\x69\xf8\x4d\x5b\xcf\x11\xa8\xfd\x00\x80\x5f\x5c\x44\x2b"
	asfAudioSpreadGUID  = "\x50\xcd\xc3\xbf\x8f\x61\xcf\x11\x8b\xb2\x00\xaa\x00\xb4\xe2\x20"
	asfExtendedTagsGUID = "\x40\xa4\xd0\xd2\x07\xe3\xd2\x11\x97\xf0\x00\xa0\xc9\x5e\xa8\x50"
	asfHeaderExtGUID    = "\xb5\x03\xbf\x5f\x2e\xa9\xcf\x11\x8e\xe3\x00\xc0\x0c\x20\x53\x65"
	asfEncryptedGUID    = "\xfb\xb3\x11\x22\x23\xbd\xd2\x11\xb4\xb7\x00\xa0\xc9\x55\xfc\x6e"
	asfExtEncryptedGUID = "\x14\xe6\x8a\x29\x22\x26\x17\x4c\xb9\x35\xda\xe0\x7e\xe9\x28\x9c"
	asfAdvEncryptedGUID = "\x33\x85\x05\x43\x81\x69\xe6\x49\x9b\x74\xad\x12\xcb\x86\xd5\x8c"
	asfMetadataGUID     = "\xea\xcb\xf8\xc5\xaf\x5b\x77\x48\x84\x67\xaa\x8c\x44\xfa\x4c\xca"
	asfMetadataLibGUID  = "\x94\x1c\x31\x44\x98\x94\x4d\x49\xa1\x41\x1d\x13\x4e\x45\x70\x54"

	asfObjectHeader = 24
	asfFileHeader   = 30
	asfDataHeader   = 50
	asfMaxObject    = 4 << 20
	asfMaxPacket    = 1 << 20
	asfMaxObjects   = 4096
	asfMaxTags      = 4096
	asfMaxTagBytes  = 4 << 20
)

// header contains the information needed to demux a WMA stream.
type header struct {
	StreamNumber   uint8
	CodecConfig    []byte
	encrypted      bool
	spread         uint8
	fileProperties bool
	broadcast      bool
	minPacketSize  int
	maxPacketSize  int
	dataOffset     int64
}

// DataOffset returns the offset of the Data Object in the file.
func (h header) DataOffset() int64 { return h.dataOffset }

// Inspect scans ASF objects without loading tags or audio.
func Inspect(src io.ReaderAt, size int64) (header, error) {
	var info header
	var header [asfFileHeader]byte
	if err := asfReadAt(src, header[:], 0); err != nil {
		return info, err
	}
	if string(header[:16]) != signature {
		return info, errUnsupported
	}
	end := binary.LittleEndian.Uint64(header[16:])
	count := binary.LittleEndian.Uint32(header[24:])
	if end < asfFileHeader || end > uint64(size) || count > asfMaxObjects {
		return info, invalid("invalid ASF header Object size or object count")
	}
	info.dataOffset = int64(end)
	budget := asfMaxObjects
	err := info.walkObjects(src, asfFileHeader, int64(end), int(count), &budget, false)
	return info, err
}

func (info *header) walkObjects(src io.ReaderAt, off, end int64, count int, budget *int, extension bool) error {
	var header [asfObjectHeader]byte
	for count != 0 && off < end {
		if *budget == 0 || end-off < asfObjectHeader {
			return invalid("invalid ASF object list at %d", off)
		}
		*budget--
		count--
		if err := asfReadAt(src, header[:], off); err != nil {
			return err
		}
		size := binary.LittleEndian.Uint64(header[16:])
		if size < asfObjectHeader || size > uint64(end-off) {
			return invalid("invalid ASF object length %d at %d", size, off)
		}
		id := string(header[:16])
		body, length := off+asfObjectHeader, int64(size)-asfObjectHeader
		off += int64(size)
		switch id {
		case asfFileGUID:
			if info.fileProperties || extension || length < 80 {
				return invalid("invalid ASF File Properties Object")
			}
			var fields [80]byte
			if err := asfReadAt(src, fields[:], body); err != nil {
				return err
			}
			info.fileProperties = true
			info.broadcast = binary.LittleEndian.Uint32(fields[64:])&1 != 0
			minPacket := binary.LittleEndian.Uint32(fields[68:])
			maxPacket := binary.LittleEndian.Uint32(fields[72:])
			if minPacket == 0 || minPacket > maxPacket || maxPacket > asfMaxPacket {
				return invalid("invalid ASF data packet size range %d to %d", minPacket, maxPacket)
			}
			info.minPacketSize, info.maxPacketSize = int(minPacket), int(maxPacket)
		case asfStreamGUID:
			if info.StreamNumber == 0 {
				if err := info.readStream(src, body, length); err != nil {
					return err
				}
			}
		case asfEncryptedGUID, asfExtEncryptedGUID, asfAdvEncryptedGUID:
			info.encrypted = true
		case asfHeaderExtGUID:
			if extension || length < 22 {
				return invalid("invalid ASF header Extension Object")
			}
			var fields [22]byte
			if err := asfReadAt(src, fields[:], body); err != nil {
				return err
			}
			bytes := int64(binary.LittleEndian.Uint32(fields[18:]))
			if bytes > length-22 {
				return invalid("invalid ASF header Extension size")
			}
			if err := info.walkObjects(src, body+22, body+22+bytes, -1, budget, true); err != nil {
				return err
			}
		}
	}
	if count > 0 || off != end {
		return invalid("ASF object count does not match the header size")
	}
	return nil
}

func (info *header) readStream(src io.ReaderAt, offset, length int64) error {
	var fields [54]byte
	if length < int64(len(fields)) {
		return invalid("short ASF Stream Properties Object")
	}
	if err := asfReadAt(src, fields[:], offset); err != nil {
		return err
	}
	if string(fields[:16]) != asfAudioGUID {
		return nil
	}
	formatSize := int64(binary.LittleEndian.Uint32(fields[40:]))
	correctionSize := int64(binary.LittleEndian.Uint32(fields[44:]))
	flags := binary.LittleEndian.Uint16(fields[48:])
	if formatSize < 18 || formatSize+correctionSize > length-int64(len(fields)) || flags&127 == 0 {
		return invalid("invalid ASF audio stream properties")
	}
	formatOffset := offset + int64(len(fields))
	var formatTag [2]byte
	if err := asfReadAt(src, formatTag[:], formatOffset); err != nil {
		return err
	}
	switch binary.LittleEndian.Uint16(formatTag[:]) {
	case 0x0160, 0x0161:
	default:
		return nil
	}
	if formatSize > 18+65535 {
		return invalid("ASF audio format is too large")
	}
	info.CodecConfig = make([]byte, int(formatSize))
	if err := asfReadAt(src, info.CodecConfig, formatOffset); err != nil {
		return err
	}
	info.StreamNumber = uint8(flags & 127)
	info.encrypted = info.encrypted || flags&0x8000 != 0
	if string(fields[16:32]) == asfAudioSpreadGUID && correctionSize != 0 {
		var spread [1]byte
		if err := asfReadAt(src, spread[:], formatOffset+formatSize); err != nil {
			return err
		}
		info.spread = spread[0]
	}
	return nil
}
