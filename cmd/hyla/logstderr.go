package main

import (
	"hyla/internal/appdir"

	"fmt"
	"os"
	"path/filepath"
	"time"
)

// logStderr appends what the program writes to its standard error, a panic's
// trace among it, to the app's log, with the line that says it started.
func logStderr() {
	dir := appdir.Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	path := filepath.Join(dir, "hyla-app.log")
	// The log that grew too long goes, as appLog's goes, rather than leave
	// this program writing to a file another removed under it.
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s hyla: started\n", time.Now().Format("2006-01-02 15:04:05.000"))
	stderrTo(f)
}
