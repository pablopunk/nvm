package extview

// dataChangedRefresh is how the page follows the extension's Views.Invalidate: the declared Refresh handler runs, or a
// view with a Search handler searches again for the text it shows. Other views have no handler to run again.
func (s *Session) dataChangedRefresh() func() {
	switch {
	case s.view.Refresh != nil && s.view.Refresh.Ref != nil:
		return s.refreshAfterMutation
	case s.view.Search != nil:
		return s.searchAgainAfterMutation
	}
	return nil
}

// searchAgainAfterMutation runs the view's Search handler again for the current text, unless the view was dismissed.
func (s *Session) searchAgainAfterMutation() {
	if !s.dismissed {
		s.refreshHost()
	}
}
