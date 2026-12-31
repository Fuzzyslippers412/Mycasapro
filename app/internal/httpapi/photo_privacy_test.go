package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image/jpeg"
	"image/png"
	"net/http"
	"strings"
	"testing"
)

const secretLocation = "GPS-37.8044,-122.2712"

func jpegSegment(marker byte, payload string) []byte {
	out := []byte{0xff, marker, 0, 0}
	binary.BigEndian.PutUint16(out[2:], uint16(len(payload)+2))
	return append(out, payload...)
}

// locatedJPEG looks like a rotated phone photo with a location, a comment, and an attached video.
func locatedJPEG(t testing.TB) []byte {
	plain := jpegBytes(t)
	exif := "Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00" + secretLocation
	out := append([]byte{0xff, 0xd8}, jpegSegment(0xe1, exif)...)
	out = append(out, jpegSegment(0xe1, "http://ns.adobe.com/xap/1.0/\x00"+secretLocation)...)
	out = append(out, jpegSegment(0xed, "Photoshop "+secretLocation)...)
	out = append(out, jpegSegment(0xe2, "MPF\x00"+secretLocation)...)
	out = append(out, jpegSegment(0xfe, secretLocation)...)
	out = append(out, plain[2:]...)
	return append(out, secretLocation...)
}

func pngChunk(kind, payload string) []byte {
	out := make([]byte, 4, len(payload)+12)
	binary.BigEndian.PutUint32(out, uint32(len(payload)))
	out = append(out, kind+payload...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE([]byte(kind+payload)))
}

func webpChunk(kind, payload string) []byte {
	out := append([]byte(kind), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(payload)))
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func TestStripPhotoMetadata(t *testing.T) {
	jpegClean, err := stripPhotoMetadata("image/jpeg", locatedJPEG(t))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(jpegClean, []byte("GPS")) {
		t.Fatal("JPEG still contains its location")
	}
	if _, err := jpeg.Decode(bytes.NewReader(jpegClean)); err != nil {
		t.Fatalf("cleaned JPEG does not open: %v", err)
	}
	if got := exifOrientation(jpegClean[6:]); got != 6 {
		t.Fatalf("rotation lost: got %d", got)
	}
	if again, err := stripPhotoMetadata("image/jpeg", jpegClean); err != nil || !bytes.Equal(again, jpegClean) {
		t.Fatalf("cleaning twice changed the photo: %v", err)
	}

	plain := pngBytes(t)
	located := append([]byte{}, plain[:33]...)
	located = append(located, pngChunk("eXIf", secretLocation)...)
	located = append(located, pngChunk("tEXt", "Comment\x00"+secretLocation)...)
	located = append(located, plain[33:]...)
	located = append(located, secretLocation...)
	pngClean, err := stripPhotoMetadata("image/png", located)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pngClean, plain) {
		t.Fatal("PNG was not reduced to its picture data")
	}
	if _, err := png.Decode(bytes.NewReader(pngClean)); err != nil {
		t.Fatal(err)
	}

	chunks := append(webpChunk("VP8X", "\x0c\x00\x00\x00\x0f\x00\x00\x07\x00\x00"), webpChunk("VP8L", "abc")...)
	chunks = append(chunks, webpChunk("EXIF", secretLocation)...)
	chunks = append(chunks, webpChunk("XMP ", secretLocation)...)
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBP"), chunks...)
	binary.LittleEndian.PutUint32(webp[4:], uint32(len(webp)-8))
	webpClean, err := stripPhotoMetadata("image/webp", webp)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(webpClean, []byte("GPS")) || webpClean[20]&0x0c != 0 || int(binary.LittleEndian.Uint32(webpClean[4:])) != len(webpClean)-8 {
		t.Fatalf("WebP not cleaned: %q", webpClean)
	}
}

func TestStripPhotoMetadataRefusesDamagedFiles(t *testing.T) {
	located := locatedJPEG(t)
	for length := range len(located) {
		clean, err := stripPhotoMetadata("image/jpeg", located[:length])
		if err == nil && bytes.Contains(clean, []byte("GPS")) {
			t.Fatalf("location survived a file cut at %d bytes", length)
		}
	}
	for _, data := range [][]byte{nil, []byte("\xff\xd8\xff\xe1\xff\xff"), []byte("\xff\xd8\xff\xd9")} {
		if _, err := stripPhotoMetadata("image/jpeg", data); err == nil {
			t.Fatalf("accepted damaged JPEG %q", data)
		}
	}
	if _, err := stripPhotoMetadata("image/png", append(append([]byte{}, pngSignature...), 0xff, 0xff, 0xff, 0xff, 'I', 'H', 'D', 'R', 0, 0, 0, 0)); err == nil {
		t.Fatal("accepted damaged PNG")
	}
	if _, err := stripPhotoMetadata("image/webp", []byte("RIFF\xff\xff\xff\xffWEBPVP8 \xff\xff\xff\xff")); err == nil {
		t.Fatal("accepted damaged WebP")
	}
}

func TestGuestSeesNoAddressOrLocationBeforeAward(t *testing.T) {
	j := newJourney(t, nil, nil)
	photo := j.upload(&j.home, j.requestPath("/attachments"), "42-Oak-Lane.jpg", "image/jpeg", locatedJPEG(t))
	if photo.code != http.StatusCreated {
		t.Fatalf("upload photo: %d %s", photo.code, photo.body)
	}
	document := j.upload(&j.home, j.requestPath("/attachments"), "deed.pdf", "application/pdf", []byte("%PDF-1.4 "+secretLocation))
	if document.code != http.StatusCreated {
		t.Fatalf("upload document: %d %s", document.code, document.body)
	}
	// A photo stored by v0.2.0 was never cleaned.
	stored, err := j.store.GetWorkRequestAttachment(context.Background(), j.home.id, j.request, photo.text("id"))
	if err != nil {
		t.Fatal(err)
	}
	if err := j.files.Delete(context.Background(), stored.StorageKey); err != nil {
		t.Fatal(err)
	}
	if err := j.files.Save(context.Background(), stored.StorageKey, locatedJPEG(t)); err != nil {
		t.Fatal(err)
	}

	token := j.invite()
	before := j.must(nil, "GET", "/api/v1/invites/"+token, nil)
	for _, secret := range []string{"Oak Lane", "94607", "deed", j.property, j.home.id, j.request, `"invite_id"`, `"work_request_id"`} {
		if strings.Contains(before.body, secret) {
			t.Errorf("guest saw %q before award: %s", secret, before.body)
		}
	}
	if !strings.Contains(before.body, `"withheld_file_count":1`) || !strings.Contains(before.body, "photo-1.jpg") {
		t.Errorf("guest was not told about shared and held-back files: %s", before.body)
	}
	shared := j.must(nil, "GET", "/api/v1/invites/"+token+"/attachments/"+photo.text("id"), nil)
	if strings.Contains(shared.body, "GPS") {
		t.Error("guest received a photo with its location")
	}
	j.refused(http.StatusForbidden, nil, "GET", "/api/v1/invites/"+token+"/attachments/"+document.text("id"), nil)

	estimateID := j.guestQuote(token, 5000)
	afterQuoteBeforeAward := j.must(nil, "GET", "/api/v1/invites/"+token, nil)
	for _, secret := range []string{"Oak Lane", "94607", j.property, j.home.id, j.request, `"invite_id"`, `"work_request_id"`} {
		if strings.Contains(afterQuoteBeforeAward.body, secret) {
			t.Errorf("guest saw %q after quote before award: %s", secret, afterQuoteBeforeAward.body)
		}
	}
	j.must(&j.home, "POST", j.requestPath("/guest-estimates/"+estimateID+"/approve"), nil)
	after := j.must(nil, "GET", "/api/v1/invites/"+token, nil)
	if !strings.Contains(after.body, testStreet) || !strings.Contains(after.body, "deed.pdf") {
		t.Errorf("awarded guest is missing the address or file: %s", after.body)
	}
	j.must(nil, "GET", "/api/v1/invites/"+token+"/attachments/"+document.text("id"), nil)
}
