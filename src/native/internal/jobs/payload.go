package jobs

// ChangedPaths is the payload key that carries the files an event names. Bursts merge their lists.
const ChangedPaths = "changedPaths"

// MissedTrigger is the payload key of a catch-up run (ReasonMissed): the TriggerKind whose due time passed unserved,
// so the run can say whether an interval or a schedule was missed.
const MissedTrigger = "missedTrigger"

// MergingPayloadValue is a payload value that combines itself with the value the next event of a burst carries for
// the same key, such as a bounded list of events. Values that are not one are replaced by the later value.
type MergingPayloadValue interface {
	MergeNext(next any) any
}

// maxChangedPaths bounds the paths a debounced burst carries into one run, newest kept.
const maxChangedPaths = 100

// mergePayloads combines the payload of a burst with the next event. Later keys win, except that a
// MergingPayloadValue merges the later value into itself; changedPaths are the union in arrival order, bounded to the
// newest maxChangedPaths. Neither input is modified.
func mergePayloads(previous, next Payload) Payload {
	if previous == nil {
		return next
	}
	if next == nil {
		return previous
	}
	merged := make(Payload, len(previous)+len(next))
	for key, value := range previous {
		merged[key] = value
	}
	for key, value := range next {
		if earlier, ok := previous[key].(MergingPayloadValue); ok {
			value = earlier.MergeNext(value)
		}
		merged[key] = value
	}
	if paths := mergedChangedPaths(previous, next); paths != nil {
		merged[ChangedPaths] = paths
	}
	return merged
}

func mergedChangedPaths(previous, next Payload) []string {
	before, beforeOK := previous[ChangedPaths].([]string)
	after, afterOK := next[ChangedPaths].([]string)
	if !beforeOK && !afterOK {
		return nil
	}
	seen := map[string]bool{}
	var paths []string
	for _, path := range append(append([]string{}, before...), after...) {
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	if len(paths) > maxChangedPaths {
		paths = paths[len(paths)-maxChangedPaths:]
	}
	return paths
}
