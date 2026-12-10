//go:build !unix

package theme

// queryOSC11 is not attempted outside Unix; COLORFGBG is used instead.
func queryOSC11() (Kind, bool) { return Dark, false }
