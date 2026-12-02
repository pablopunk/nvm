package backend

// ErrorFromResponse is the error of a backend response another process received for this account, such as the pi
// host's model request: the same kind, code and notice data as a refused request of this client.
func ErrorFromResponse(status int, retryAfter string, body []byte) *Error {
	return errorFromResponse(status, retryAfter, body)
}
