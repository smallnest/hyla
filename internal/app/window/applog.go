package window

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"hyla/internal/appdir"
)

// appLog writes a line to the app's log, $HYLA_HOME/hyla-app.log, for what
// the code cannot see otherwise, as a pane's terminal that ended: it never
// fails, and says nothing where the log cannot be written.
func appLog(format string, args ...any) {
	path := filepath.Join(appdir.Dir(), "hyla-app.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
}
