package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"hyla/internal/client"
	"hyla/internal/profile"
)

func profileUsage() error {
	return usageErr(`hyla profile list [--json]
hyla profile save <name> [--force]
hyla profile save --file <path> [--name <name>] [--force]
hyla profile load <name> [--yes]
hyla profile load --file <path> [--yes]
hyla profile import <path> [--name <name>] [--yes] [--force]
hyla profile export <name> <path> [--yes] [--force]
hyla profile rename <from> <to>
hyla profile delete <name> [--yes]
hyla profile previous [--yes]`)
}

func profileCmd(args []string) error {
	if len(args) == 0 {
		return profileUsage()
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list", "ls":
		return profileListCmd(rest)
	case "save":
		return profileSaveCmd(rest)
	case "load":
		return profileLoadCmd(rest)
	case "import":
		return profileImportCmd(rest)
	case "export":
		return profileExportCmd(rest)
	case "rename":
		return profileRenameCmd(rest)
	case "delete", "rm":
		return profileDeleteCmd(rest)
	case "previous", "restore-previous":
		return profilePreviousCmd(rest)
	}
	return profileUsage()
}

// profilePath resolves a local file argument to a path the daemon means
// the same way, whatever its working directory is.
func profilePath(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	return filepath.Abs(path)
}

func connectProfile() (*client.Client, error) {
	c, err := client.Connect(true)
	if err != nil {
		return nil, fmt.Errorf("%w: Hyla or hylad is not running: %v", errUnreachable, err)
	}
	return c, nil
}

func profileErr(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "profile not found") {
		return fmt.Errorf("%w: %v", errNotFound, err)
	}
	return err
}

func profileConfirm(prompt string) (bool, error) {
	return profileConfirmFlag(prompt, "--yes")
}

func profileConfirmFlag(prompt, flag string) (bool, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, usageErr("%s: confirmation required, pass %s", prompt, flag)
	}
	fmt.Fprintf(os.Stderr, "%s [y/N] ", prompt)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", nil
}

func printProfileSummary(s profile.Summary) {
	name := s.Name
	if name == "" {
		name = s.Path
	}
	fmt.Printf("profile: %s\n", name)
	if s.Path != "" {
		fmt.Printf("  file: %s\n", s.Path)
	}
	if s.SavedAt > 0 {
		fmt.Printf("  saved: %s\n", time.UnixMilli(s.SavedAt).Format("2006-01-02 15:04"))
	}
	fmt.Printf("  projects: %d, sessions: %d, panes: %d, plugins: %d\n", s.Projects, s.Sessions, s.Panes, s.Plugins)
	if s.AgentSessions > 0 || s.Commands > 0 {
		fmt.Printf("  agent sessions to resume: %d, startup commands: %d\n", s.AgentSessions, s.Commands)
	}
	if s.HasSecrets {
		fmt.Println("  warning: this profile contains secrets (tokens, credentials or environment values) in plain JSON")
	}
	for _, w := range s.Warnings {
		fmt.Printf("  warning: %s\n", w)
	}
}

func printProfileResult(res profile.LoadResult) {
	name := res.Name
	if name == "" {
		name = res.Path
	}
	fmt.Printf("loaded profile %q: %d projects, %d sessions, %d panes\n", name, res.Projects, res.Sessions, res.Panes)
	for _, w := range res.Warnings {
		fmt.Printf("  warning: %s\n", w)
	}
}

func profileListCmd(args []string) error {
	f, err := parse(args, nil, map[string]string{"json": "json", "j": "json"})
	if err != nil {
		return err
	}
	if len(f.pos) != 0 {
		return profileUsage()
	}
	c, err := connectProfile()
	if err != nil {
		return err
	}
	defer c.Close()
	var res profile.ListResult
	if err := c.Call("profile.list", nil, &res); err != nil {
		return profileErr(err)
	}
	if f.set["json"] {
		return printJSON(res.Profiles)
	}
	for _, p := range res.Profiles {
		if p.Error != "" {
			fmt.Printf("%s\tinvalid: %s\n", p.Name, p.Error)
			continue
		}
		when := time.UnixMilli(p.SavedAt).Format("2006-01-02 15:04")
		fmt.Printf("%s\t%s\t%d sessions\t%d panes\t%d projects\n", p.Name, when, p.Sessions, p.Panes, p.Projects)
	}
	return nil
}

func profileSaveCmd(args []string) error {
	f, err := parse(args, map[string]string{"file": "file", "name": "name"}, map[string]string{"force": "force", "f": "force"})
	if err != nil {
		return err
	}
	path, err := profilePath(f.vals["file"])
	if err != nil {
		return err
	}
	name := f.vals["name"]
	if len(f.pos) > 0 {
		if name != "" {
			return usageErr("profile save: give a name or --name, not both")
		}
		name = f.pos[0]
	}
	if name == "" && path == "" {
		return profileUsage()
	}
	c, err := connectProfile()
	if err != nil {
		return err
	}
	defer c.Close()
	params := profile.SaveParams{Source: profile.Source{Name: name, Path: path}, Overwrite: f.set["force"]}
	var summary profile.Summary
	err = c.Call("profile.save", params, &summary)
	if err != nil && strings.Contains(err.Error(), profile.ErrExists.Error()) && !f.set["force"] {
		yes, cerr := profileConfirmFlag(fmt.Sprintf("profile %q already exists; overwrite?", name), "--force")
		if cerr != nil {
			return cerr
		}
		if !yes {
			return errors.New("not saved")
		}
		params.Overwrite = true
		err = c.Call("profile.save", params, &summary)
	}
	if err != nil {
		return profileErr(err)
	}
	fmt.Printf("saved profile %q", displayProfileName(summary.Name, summary.Path))
	if summary.Path != "" {
		fmt.Printf(" to %s", summary.Path)
	}
	fmt.Println()
	return nil
}

func displayProfileName(name, path string) string {
	if name != "" {
		return name
	}
	return path
}

func inspectProfile(c *client.Client, src profile.Source) (profile.InspectResult, error) {
	var res profile.InspectResult
	if err := c.Call("profile.inspect", src, &res); err != nil {
		return res, profileErr(err)
	}
	return res, nil
}

func profileLoadCmd(args []string) error {
	f, err := parse(args, map[string]string{"file": "file"}, map[string]string{"yes": "yes", "y": "yes"})
	if err != nil {
		return err
	}
	path, err := profilePath(f.vals["file"])
	if err != nil {
		return err
	}
	name := ""
	if len(f.pos) > 0 {
		if path != "" {
			return usageErr("profile load: give a name or --file, not both")
		}
		name = f.pos[0]
	}
	if name == "" && path == "" {
		return profileUsage()
	}
	c, err := connectProfile()
	if err != nil {
		return err
	}
	defer c.Close()
	src := profile.Source{Name: name, Path: path}
	info, err := inspectProfile(c, src)
	if err != nil {
		return err
	}
	printProfileSummary(info.Summary)
	fmt.Printf("  running panes to end: %d\n", info.Running)
	if !f.set["yes"] {
		ok, cerr := profileConfirm(fmt.Sprintf("Loading ends %d running panes and applies this profile. Continue?", info.Running))
		if cerr != nil {
			return cerr
		}
		if !ok {
			return errors.New("cancelled")
		}
	}
	var res profile.LoadResult
	if err := c.Call("profile.load", profile.LoadParams{Source: src}, &res); err != nil {
		return profileErr(err)
	}
	printProfileResult(res)
	return nil
}

func profilePreviousCmd(args []string) error {
	f, err := parse(args, nil, map[string]string{"yes": "yes", "y": "yes"})
	if err != nil {
		return err
	}
	if len(f.pos) != 0 {
		return profileUsage()
	}
	c, err := connectProfile()
	if err != nil {
		return err
	}
	defer c.Close()
	info, err := inspectProfile(c, profile.Source{Path: profile.PreviousPath()})
	if err != nil {
		return err
	}
	printProfileSummary(info.Summary)
	fmt.Printf("  running panes to end: %d\n", info.Running)
	if !f.set["yes"] {
		ok, cerr := profileConfirm(fmt.Sprintf("Restore the previous state? This ends %d running panes.", info.Running))
		if cerr != nil {
			return cerr
		}
		if !ok {
			return errors.New("cancelled")
		}
	}
	var res profile.LoadResult
	if err := c.Call("profile.previous", nil, &res); err != nil {
		return profileErr(err)
	}
	printProfileResult(res)
	return nil
}

func profileImportCmd(args []string) error {
	f, err := parse(args, map[string]string{"name": "name"}, map[string]string{"yes": "yes", "y": "yes", "force": "force", "f": "force"})
	if err != nil {
		return err
	}
	if len(f.pos) != 1 {
		return profileUsage()
	}
	path, err := profilePath(f.pos[0])
	if err != nil {
		return err
	}
	c, err := connectProfile()
	if err != nil {
		return err
	}
	defer c.Close()
	info, err := inspectProfile(c, profile.Source{Path: path})
	if err != nil {
		return err
	}
	name := f.vals["name"]
	if name == "" {
		if info.Name != "" {
			name = info.Name
		}
	}
	if name == "" {
		name = profile.NameFromPath(path)
	}
	fmt.Printf("import profile %q from %s\n", name, path)
	fmt.Printf("  %d projects, %d sessions, %d panes, %d plugins\n", info.Projects, info.Sessions, info.Panes, info.Plugins)
	if info.AgentSessions > 0 || info.Commands > 0 {
		fmt.Printf("  agent sessions to resume: %d, startup commands: %d\n", info.AgentSessions, info.Commands)
	}
	if info.HasSecrets {
		fmt.Println("  contains secrets: yes (plain JSON; loading may start agent sessions and apply environment variables)")
	}
	for _, w := range info.Warnings {
		fmt.Printf("  warning: %s\n", w)
	}
	if !f.set["yes"] {
		ok, cerr := profileConfirm("Import this profile into Hyla?")
		if cerr != nil {
			return cerr
		}
		if !ok {
			return errors.New("cancelled")
		}
	}
	var meta profile.Meta
	err = c.Call("profile.import", profile.ImportParams{Path: path, Name: name, Overwrite: f.set["force"]}, &meta)
	if err != nil && strings.Contains(err.Error(), profile.ErrExists.Error()) && !f.set["force"] && term.IsTerminal(int(os.Stdin.Fd())) {
		ok, cerr := profileConfirmFlag(fmt.Sprintf("profile %q already exists; overwrite?", name), "--force")
		if cerr != nil {
			return cerr
		}
		if !ok {
			return errors.New("cancelled")
		}
		err = c.Call("profile.import", profile.ImportParams{Path: path, Name: name, Overwrite: true}, &meta)
	}
	if err != nil {
		return profileErr(err)
	}
	fmt.Printf("imported profile %q\n", meta.Name)
	return nil
}

func profileExportCmd(args []string) error {
	f, err := parse(args, nil, map[string]string{"force": "force", "f": "force", "yes": "yes", "y": "yes"})
	if err != nil {
		return err
	}
	if len(f.pos) != 2 {
		return profileUsage()
	}
	name := f.pos[0]
	dest, err := profilePath(f.pos[1])
	if err != nil {
		return err
	}
	c, err := connectProfile()
	if err != nil {
		return err
	}
	defer c.Close()
	info, err := inspectProfile(c, profile.Source{Name: name})
	if err != nil {
		return err
	}
	printProfileSummary(info.Summary)
	if info.HasSecrets && !f.set["yes"] {
		ok, cerr := profileConfirmFlag("This profile contains secrets; exporting writes them in unencrypted JSON. Continue?", "--yes")
		if cerr != nil {
			return cerr
		}
		if !ok {
			return errors.New("cancelled")
		}
	}
	overwrite := f.set["force"]
	if _, serr := os.Stat(dest); serr == nil && !overwrite {
		ok, cerr := profileConfirmFlag(fmt.Sprintf("%s exists; overwrite?", dest), "--force")
		if cerr != nil {
			return cerr
		}
		if !ok {
			return errors.New("cancelled")
		}
		overwrite = true
	}
	var ok bool
	if err := c.Call("profile.export", profile.ExportParams{Name: name, Path: dest, Overwrite: overwrite}, &ok); err != nil {
		if strings.Contains(err.Error(), profile.ErrExists.Error()) {
			return usageErr("%s exists; pass --force", dest)
		}
		return profileErr(err)
	}
	fmt.Printf("exported profile %q to %s\n", name, dest)
	return nil
}

func profileRenameCmd(args []string) error {
	f, err := parse(args, nil, nil)
	if err != nil {
		return err
	}
	if len(f.pos) != 2 {
		return profileUsage()
	}
	c, err := connectProfile()
	if err != nil {
		return err
	}
	defer c.Close()
	var ok bool
	if err := c.Call("profile.rename", profile.RenameParams{From: f.pos[0], To: f.pos[1]}, &ok); err != nil {
		return profileErr(err)
	}
	fmt.Printf("renamed profile %q to %q\n", f.pos[0], f.pos[1])
	return nil
}

func profileDeleteCmd(args []string) error {
	f, err := parse(args, nil, map[string]string{"yes": "yes", "y": "yes"})
	if err != nil {
		return err
	}
	if len(f.pos) != 1 {
		return profileUsage()
	}
	name := f.pos[0]
	if !f.set["yes"] {
		ok, cerr := profileConfirm(fmt.Sprintf("Delete profile %q?", name))
		if cerr != nil {
			return cerr
		}
		if !ok {
			return errors.New("cancelled")
		}
	}
	c, err := connectProfile()
	if err != nil {
		return err
	}
	defer c.Close()
	var ok bool
	if err := c.Call("profile.delete", profile.DeleteParams{Name: name}, &ok); err != nil {
		return profileErr(err)
	}
	fmt.Printf("deleted profile %q\n", name)
	return nil
}
