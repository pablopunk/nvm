package real

import "strconv"

// volumeSerialAndFileIndex is the device and object id of a Windows file: its volume serial number, and its 64-bit file
// index on that volume. Every OS builds it so its tests run everywhere.
func volumeSerialAndFileIndex(volumeSerial, indexHigh, indexLow uint32) (device, id string) {
	return strconv.FormatUint(uint64(volumeSerial), 10), strconv.FormatUint(uint64(indexHigh)<<32|uint64(indexLow), 10)
}
