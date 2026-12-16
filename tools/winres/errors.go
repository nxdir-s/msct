package main

// ErrRead is an input file or folder that could not be read.
type ErrRead struct {
	path string
	err  error
}

func (e *ErrRead) Error() string {
	return "reading " + e.path + ": " + e.err.Error()
}

func (e *ErrRead) Unwrap() error {
	return e.err
}

// ErrWrite is an output file that could not be written.
type ErrWrite struct {
	path string
	err  error
}

func (e *ErrWrite) Error() string {
	return "writing " + e.path + ": " + e.err.Error()
}

func (e *ErrWrite) Unwrap() error {
	return e.err
}

// ErrBadIcon is a PNG or a .ico that cannot be an icon picture.
type ErrBadIcon struct {
	name   string
	reason string
}

func (e *ErrBadIcon) Error() string {
	return e.name + ": " + e.reason
}

// ErrBadVersion is a -version that is not one to four numbers of 0 to 65535
// joined by dots.
type ErrBadVersion struct {
	text string
}

func (e *ErrBadVersion) Error() string {
	return "version '" + e.text + "' is not 1 to 4 dot-separated numbers of 0 to 65535"
}

// ErrBadManifest is a manifest that is not a well-formed application
// manifest.
type ErrBadManifest struct {
	reason string
}

func (e *ErrBadManifest) Error() string {
	return "manifest: " + e.reason
}

// ErrBadResource is a resource tree the writer cannot lay out.
type ErrBadResource struct {
	reason string
}

func (e *ErrBadResource) Error() string {
	return "resources: " + e.reason
}

// ErrCheck is a linked exe whose resources -check finds missing or
// malformed: part names what (the exe, the icon, the version, the
// manifest).
type ErrCheck struct {
	part   string
	reason string
}

func (e *ErrCheck) Error() string {
	return e.part + ": " + e.reason
}
