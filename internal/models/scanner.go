package models

// ScannerFunc adapts a function to the ContentScanner interface.
type ScannerFunc func(text string) []SignalEntry

// ScanText calls the wrapped function.
func (f ScannerFunc) ScanText(text string) []SignalEntry {
	return f(text)
}
