//go:build !windows

package spell

type none struct{}

// New returns the computer's spell checker.
func New() Checker { return none{} }

func (none) Languages() ([]Language, error)             { return nil, ErrUnavailable }
func (none) Wrong(_, _ []string) ([]string, error)      { return nil, ErrUnavailable }
func (none) Suggest([]string, string) ([]string, error) { return nil, ErrUnavailable }
