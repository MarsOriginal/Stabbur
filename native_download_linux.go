package main

import "os"

// Linux is available for backend testing. The desktop packages target macOS and Windows.
func preserveDownloadOrigin(source, target *os.File) error { return nil }
