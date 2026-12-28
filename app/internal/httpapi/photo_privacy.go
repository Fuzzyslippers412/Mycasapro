package httpapi

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
)

var errUnreadablePhoto = errors.New("photo could not be read")

// shareableBeforeAward reports whether a file type can be stripped of hidden data.
// HEIC and PDF files can carry a location or an author and are held back until award.
func shareableBeforeAward(contentType string) bool {
	return contentType == "image/jpeg" || contentType == "image/png" || contentType == "image/webp"
}

// stripPhotoMetadata removes location, device, author, and comment data without
// re-encoding the picture. Types it cannot clean are returned unchanged.
func stripPhotoMetadata(contentType string, data []byte) ([]byte, error) {
	switch contentType {
	case "image/jpeg":
		return stripJPEG(data)
	case "image/png":
		return stripPNG(data)
	case "image/webp":
		return stripWebP(data)
	default:
		return data, nil
	}
}

func stripJPEG(data []byte) ([]byte, error) {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return nil, errUnreadablePhoto
	}
	body := make([]byte, 0, len(data))
	orientation := uint16(0)
	sawScan := false
	position := 2
	for {
		if position >= len(data) {
			if !sawScan {
				return nil, errUnreadablePhoto
			}
			break // Some cameras omit the end marker.
		}
		if data[position] != 0xff {
			return nil, errUnreadablePhoto
		}
		for position < len(data) && data[position] == 0xff {
			position++
		}
		if position >= len(data) {
			return nil, errUnreadablePhoto
		}
		marker := data[position]
		position++
		if marker == 0xd9 {
			break // Anything after the end marker, such as an embedded video, is dropped.
		}
		if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			body = append(body, 0xff, marker)
			continue
		}
		if marker == 0x00 || marker == 0xd8 || position+2 > len(data) {
			return nil, errUnreadablePhoto
		}
		size := int(binary.BigEndian.Uint16(data[position:]))
		if size < 2 || position+size > len(data) {
			return nil, errUnreadablePhoto
		}
		payload := data[position+2 : position+size]
		if marker == 0xe1 && orientation == 0 {
			orientation = exifOrientation(payload)
		}
		if keepJPEGSegment(marker, payload) {
			body = append(body, 0xff, marker)
			body = append(body, data[position:position+size]...)
		}
		position += size
		if marker == 0xda {
			sawScan = true
			start := position
			for position < len(data) {
				if data[position] == 0xff && position+1 < len(data) {
					next := data[position+1]
					if next != 0x00 && next != 0xff && (next < 0xd0 || next > 0xd7) {
						break
					}
				}
				position++
			}
			body = append(body, data[start:position]...)
		}
	}
	if !sawScan {
		return nil, errUnreadablePhoto
	}
	out := make([]byte, 0, len(body)+40)
	out = append(out, 0xff, 0xd8)
	if orientation > 1 && orientation <= 8 {
		// Keep only the rotation, or phone photos would appear sideways.
		out = append(out, 0xff, 0xe1, 0x00, 0x22)
		out = append(out, "Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00"...)
		out = append(out, byte(orientation), 0, 0, 0, 0, 0, 0, 0)
	}
	out = append(out, body...)
	return append(out, 0xff, 0xd9), nil
}

func keepJPEGSegment(marker byte, payload []byte) bool {
	switch {
	case marker == 0xe0:
		return bytes.HasPrefix(payload, []byte("JFIF\x00"))
	case marker == 0xe2:
		return bytes.HasPrefix(payload, []byte("ICC_PROFILE\x00"))
	case marker == 0xee:
		return bytes.HasPrefix(payload, []byte("Adobe"))
	case marker >= 0xe0 && marker <= 0xef, marker == 0xfe:
		return false
	default:
		return true
	}
}

func exifOrientation(payload []byte) uint16 {
	tiff, ok := bytes.CutPrefix(payload, []byte("Exif\x00\x00"))
	if !ok || len(tiff) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	offset := uint64(order.Uint32(tiff[4:]))
	if offset+2 > uint64(len(tiff)) {
		return 0
	}
	count := uint64(order.Uint16(tiff[offset:]))
	for index := range count {
		entry := offset + 2 + index*12
		if entry+12 > uint64(len(tiff)) {
			return 0
		}
		if order.Uint16(tiff[entry:]) == 0x0112 {
			return order.Uint16(tiff[entry+8:])
		}
	}
	return 0
}

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

var keptPNGChunks = []string{
	"IHDR", "PLTE", "IDAT", "IEND", "tRNS", "cHRM", "gAMA", "iCCP", "sBIT", "sRGB", "cICP", "bKGD", "pHYs", "acTL", "fcTL", "fdAT",
}

func stripPNG(data []byte) ([]byte, error) {
	if !bytes.HasPrefix(data, pngSignature) {
		return nil, errUnreadablePhoto
	}
	out := make([]byte, 0, len(data))
	out = append(out, pngSignature...)
	for position := len(pngSignature); position+12 <= len(data); {
		size := uint64(binary.BigEndian.Uint32(data[position:]))
		end := uint64(position) + 12 + size
		if end > uint64(len(data)) {
			return nil, errUnreadablePhoto
		}
		kind := string(data[position+4 : position+8])
		if position == len(pngSignature) && kind != "IHDR" {
			return nil, errUnreadablePhoto
		}
		if slices.Contains(keptPNGChunks, kind) {
			out = append(out, data[position:end]...)
		}
		if kind == "IEND" {
			return out, nil
		}
		position = int(end)
	}
	return nil, errUnreadablePhoto
}

var keptWebPChunks = []string{"VP8 ", "VP8L", "VP8X", "ALPH", "ANIM", "ANMF", "ICCP"}

func stripWebP(data []byte) ([]byte, error) {
	if len(data) < 20 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, errUnreadablePhoto
	}
	end := uint64(binary.LittleEndian.Uint32(data[4:])) + 8
	if end > uint64(len(data)) {
		return nil, errUnreadablePhoto
	}
	out := make([]byte, 0, end)
	out = append(out, data[:12]...)
	sawImage := false
	for position := uint64(12); position+8 <= end; {
		size := uint64(binary.LittleEndian.Uint32(data[position+4:]))
		next := position + 8 + size + size%2
		if position+8+size > end {
			return nil, errUnreadablePhoto
		}
		kind := string(data[position : position+4])
		if slices.Contains(keptWebPChunks, kind) {
			start := len(out)
			out = append(out, data[position:position+8+size]...)
			if size%2 == 1 {
				out = append(out, 0)
			}
			if kind == "VP8X" && size >= 1 {
				out[start+8] &^= 0x0c // No longer contains Exif or XMP.
			}
			sawImage = sawImage || kind == "VP8 " || kind == "VP8L" || kind == "ANMF"
		}
		position = next
	}
	if !sawImage {
		return nil, errUnreadablePhoto
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out, nil
}
