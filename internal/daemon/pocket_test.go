package daemon_test

// A test package of the daemon, outside it, imports pocket, whose server
// registers with daemon as hylad's build does: the tests in package
// daemon then find one, as TestTCPListenerDesktopViewerConnects does.

import (
	_ "hyla/internal/pocket"
)
