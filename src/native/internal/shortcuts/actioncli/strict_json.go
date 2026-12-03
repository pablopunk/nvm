package actioncli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// errRepeatedKey reports a JSON object that names one key twice. encoding/json keeps the last value silently, so a
// request a client wrote twice would mean something other than what a reader of its bytes sees.
var errRepeatedKey = errors.New("a JSON object repeats a key")

// refuseRepeatedKeys walks every object in data and fails on a key named twice in one object.
func refuseRepeatedKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var objects []map[string]bool
	expectKey := func() bool { return len(objects) > 0 && objects[len(objects)-1] != nil }
	var keyPending []bool
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case json.Delim:
			switch value {
			case '{':
				objects = append(objects, map[string]bool{})
				keyPending = append(keyPending, true)
			case '[':
				objects = append(objects, nil)
				keyPending = append(keyPending, false)
			default:
				objects, keyPending = objects[:len(objects)-1], keyPending[:len(keyPending)-1]
				markValueRead(keyPending)
			}
			continue
		case string:
			if expectKey() && keyPending[len(keyPending)-1] {
				if objects[len(objects)-1][value] {
					return errRepeatedKey
				}
				objects[len(objects)-1][value] = true
				keyPending[len(keyPending)-1] = false
				continue
			}
		}
		markValueRead(keyPending)
	}
}

// markValueRead notes that the open object's value was read, so its next string is a key again.
func markValueRead(keyPending []bool) {
	if len(keyPending) > 0 {
		keyPending[len(keyPending)-1] = true
	}
}
