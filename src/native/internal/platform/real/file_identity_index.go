package real

import (
	"io/fs"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Windows file attribute bits a file identity reads. They are spelled here so every OS builds the identity and tests it.
const (
	windowsAttributeReadOnly     = 0x1
	windowsAttributeDirectory    = 0x10
	windowsAttributeReparsePoint = 0x400
)

// windowsHandleFacts are what one GetFileInformationByHandle call reports about a Windows file: every field comes from
// the same open handle, so they describe one file even when another replaces it under the same name meanwhile.
type windowsHandleFacts struct {
	volumeSerial, indexHigh, indexLow uint32
	sizeHigh, sizeLow                 uint32
	attributes                        uint32
	modTimeNs                         int64
}

// identity is the file identity of the facts: the volume serial and 64-bit file index, with the size, write time and
// the mode Go gives these attributes.
func (facts windowsHandleFacts) identity() platform.FileIdentity {
	device, id := volumeSerialAndFileIndex(facts.volumeSerial, facts.indexHigh, facts.indexLow)
	return platform.FileIdentity{
		Device:    device,
		ID:        id,
		Size:      int64(facts.sizeHigh)<<32 | int64(facts.sizeLow),
		ModTimeNs: facts.modTimeNs,
		Mode:      uint32(modeOfWindowsAttributes(facts.attributes)),
	}
}

// modeOfWindowsAttributes is the mode Go's Lstat gives these attributes: read-only or writable permission bits, a
// folder, and a reparse point read as a link.
func modeOfWindowsAttributes(attributes uint32) fs.FileMode {
	mode := fs.FileMode(0o666)
	if attributes&windowsAttributeReadOnly != 0 {
		mode = 0o444
	}
	if attributes&windowsAttributeDirectory != 0 {
		mode |= fs.ModeDir | 0o111
	}
	if attributes&windowsAttributeReparsePoint != 0 {
		mode |= fs.ModeSymlink
	}
	return mode
}

// volumeSerialAndFileIndex is the device and object id of a Windows file: its volume serial number, and its 64-bit file
// index on that volume. Every OS builds it so its tests run everywhere.
func volumeSerialAndFileIndex(volumeSerial, indexHigh, indexLow uint32) (device, id string) {
	return strconv.FormatUint(uint64(volumeSerial), 10), strconv.FormatUint(uint64(indexHigh)<<32|uint64(indexLow), 10)
}
