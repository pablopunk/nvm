package actioncli

import (
	"encoding/json"
	"errors"
	"slices"
)

// argumentPair is one argument on the wire. Arguments travel as an ordered list of pairs, not as a JSON object, so the
// receiving instance sees every name a client sent: a repeated name or a null value is refused, never merged.
type argumentPair struct {
	Name  *string `json:"name"`
	Value *string `json:"value"`
}

var errMalformedArguments = errors.New("the arguments must be name and value pairs, each name once")

// MarshalJSON writes the arguments as pairs sorted by name, so a request's bytes do not depend on map order.
func (a Arguments) MarshalJSON() ([]byte, error) {
	names := make([]string, 0, len(a))
	for name := range a {
		names = append(names, name)
	}
	slices.Sort(names)
	pairs := make([]argumentPair, 0, len(names))
	for _, name := range names {
		value := a[name]
		pairs = append(pairs, argumentPair{Name: &name, Value: &value})
	}
	return json.Marshal(pairs)
}

// UnmarshalJSON reads pairs and refuses a missing or null name or value and a name given twice.
func (a *Arguments) UnmarshalJSON(data []byte) error {
	var pairs []argumentPair
	if err := json.Unmarshal(data, &pairs); err != nil {
		return errMalformedArguments
	}
	if pairs == nil {
		*a = nil
		return nil
	}
	decoded := make(Arguments, len(pairs))
	for _, pair := range pairs {
		if pair.Name == nil || pair.Value == nil {
			return errMalformedArguments
		}
		if _, repeated := decoded[*pair.Name]; repeated {
			return errMalformedArguments
		}
		decoded[*pair.Name] = *pair.Value
	}
	*a = decoded
	return nil
}
