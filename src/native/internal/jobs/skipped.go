package jobs

// Skipped records a missing prerequisite without counting a failure, retrying or halting the job.
// The declaration and its ordinary event/interval schedule remain intact. Only pre-effect checks may return it.
type Skipped struct{ Reason string }

func (s Skipped) Error() string { return s.Reason }

// ExpectedFailure is a failed run the job expects from time to time, such as a feed the network cannot reach. It counts
// as a failure in the history, backoff and halt policy, but it is not reported as an exception. A panic still is.
type ExpectedFailure struct{ Err error }

func (f ExpectedFailure) Error() string { return f.Err.Error() }

func (f ExpectedFailure) Unwrap() error { return f.Err }
