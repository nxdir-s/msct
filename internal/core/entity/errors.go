package entity

// ErrBadAsset is an asset file that cannot be used: it does not parse, or
// something the readers need is missing from it or has the wrong shape.
type ErrBadAsset struct {
	// Asset names the file, such as "exp_font.json".
	Asset string
	// Reason says what is wrong.
	Reason string
	// Err is the cause, or nil.
	Err error
}

func (e *ErrBadAsset) Error() string {
	msg := "bad asset " + e.Asset + ": " + e.Reason
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}

	return msg
}

func (e *ErrBadAsset) Unwrap() error {
	return e.Err
}
