package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hyla/internal/build"
	"hyla/internal/client"
	"hyla/internal/proto"
	"hyla/internal/update"
)

// updateCmd is `hyla update`: what this machine's Hyla can update, from
// the command line.
//
// The desktop app updates itself through its own updater, which checks a
// manifest and stages the new bundle for the next relaunch; the CLI asks
// the running app to check now, and says what it found. The server build
// updates itself in place, as hyla daemon update does.
func updateCmd(args []string) error {
	f, err := parse(args, nil, map[string]string{"json": "json", "j": "json"})
	if err != nil {
		return err
	}
	if len(f.pos) > 0 {
		return usageErr("hyla update [--json]")
	}
	if build.Server {
		if f.set["json"] {
			return errors.New("hyla update --json is of the app's update check; the server build updates in place")
		}
		return updateServer("")
	}
	return updateApp(f.set["json"])
}

// updateServer is the server build's self-update, which `hyla update` and
// `hyla daemon update <version>` share. A named version is the user's to
// go back to; none installs the latest and refuses a downgrade.
func updateServer(version string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if version == "" {
		v, err := update.Latest(ctx)
		if err != nil {
			return err
		}
		version = v
	}
	if strings.TrimPrefix(version, "v") == build.Version() {
		fmt.Printf("Hyla %s is installed\n", build.Version())
		return nil
	}
	if err := update.Install(ctx, version, update.InstallDir(), build.Version(), version != ""); err != nil {
		return err
	}
	fmt.Printf("installed Hyla %s: hylad runs it as it restarts (hyla daemon restart), its sessions with it\n", strings.TrimPrefix(version, "v"))
	return nil
}

// updateApp asks the running app to check its update feed now. The app's
// updater stages the new version; the new one runs when the user relaunches
// the app, as its own window offers to.
func updateApp(asJSON bool) error {
	c, err := client.Connect(true)
	if err != nil {
		return fmt.Errorf("%w: the app is not running: %v", errUnreachable, err)
	}
	defer c.Close()
	var res proto.UpdateCheck
	if err := c.Call("update.check", nil, &res); err != nil {
		if strings.Contains(err.Error(), "unknown method") {
			return errors.New("this hylad cannot ask the app to update: update Hyla, or run hyla daemon restart")
		}
		return err
	}
	if asJSON {
		if err := printJSON(res); err != nil {
			return err
		}
		if res.Error != "" {
			return errors.New(res.Error)
		}
		return nil
	}
	switch {
	case res.Error != "":
		return errors.New(res.Error)
	case res.Installed:
		fmt.Printf("Hyla %s downloaded and staged: relaunch the app to run it\n", res.Version)
	case res.Version != "":
		fmt.Printf("Hyla %s is available: the app's update window offers to install it\n", res.Version)
	default:
		v := build.Version()
		if v == "" {
			v = "dev"
		}
		fmt.Printf("Hyla %s is up to date\n", v)
	}
	return nil
}
