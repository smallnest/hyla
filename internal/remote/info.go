package remote

import (
	"hyla/internal/paths"

	"os"
	"os/user"
	"runtime"

	"hyla/internal/build"
	"hyla/internal/proto"
	"hyla/internal/update"
)

// LocalInfo describes this machine to a remote client, which peer names.
func LocalInfo(peer string) proto.HostInfo {
	h := proto.HostInfo{OS: runtime.GOOS, Arch: runtime.GOARCH, Home: paths.Home(),
		Hyla: build.Version(), Version: proto.Version, Server: build.Server, Peer: peer,
		Updates: build.Server && update.Managed(update.InstallDir())}
	h.Hostname, _ = os.Hostname()
	if u, err := user.Current(); err == nil {
		h.User = u.Username
	}
	return h
}
