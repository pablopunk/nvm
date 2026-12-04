package protocol

import "strings"

// RevisionArgPrefix starts the child argument that names the revision of the extension files the host scanned
// (bundle.Hash). The child loads its source only when the folder still hashes to it.
const RevisionArgPrefix = "--revision="

// SourceChangedMessage is the child's load failure when the folder no longer hashes to the scanned revision. The host
// then scans again instead of running code it never scanned.
const SourceChangedMessage = "the extension changed on disk since it was scanned"

// RevisionOf returns the revision a child's arguments name, or "" when none does.
func RevisionOf(args []string) string {
	for _, arg := range args {
		if revision, ok := strings.CutPrefix(arg, RevisionArgPrefix); ok {
			return revision
		}
	}
	return ""
}
