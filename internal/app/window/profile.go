package window

import (
	"errors"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"hyla/internal/app/prefs"
	"hyla/internal/profile"
	"hyla/internal/remote"
	"hyla/internal/settings"
	"hyla/internal/ui/confirm"
	"hyla/locales"
)

// Profiles returns the managed profiles as last refreshed.
func (a *App) Profiles() []profile.Meta { return a.Ss.Profiles }

// ProfilesLoaded reports whether the profile list has been requested.
func (a *App) ProfilesLoaded() bool { return a.Ss.ProfilesLoaded }

func (a *App) profileCall(method string, params, out any, done func(error)) {
	h := a.Local()
	if h == nil || h.Client == nil {
		err := errors.New("hylad is not connected")
		if a.loop == nil {
			done(err)
		} else {
			a.UpdateNow(func() { done(err) })
		}
		return
	}
	go func() {
		err := h.Client.Call(method, params, out)
		if a.loop == nil {
			done(err)
			return
		}
		a.UpdateNow(func() { done(err) })
	}()
}

// RefreshProfiles asks the daemon for the managed profile list.
func (a *App) RefreshProfiles() {
	a.Ss.ProfilesLoaded = true
	var res profile.ListResult
	a.profileCall("profile.list", nil, &res, func(err error) {
		if err != nil {
			a.toast(locales.ToastProfilesFailed(err.Error()))
			return
		}
		a.Ss.Profiles = res.Profiles
		if a.SetWin != nil {
			a.SetWin.Invalidate()
		}
	})
}

// ProfileSave saves the current state as a managed profile.
func (a *App) ProfileSave(name string, overwrite bool) {
	a.savePrefs()
	var res profile.Summary
	a.profileCall("profile.save", profile.SaveParams{Source: profile.Source{Name: name}, Overwrite: overwrite}, &res, func(err error) {
		if err != nil && !overwrite && strings.Contains(err.Error(), profile.ErrExists.Error()) {
			a.Ss.Confirm = &confirm.Ask{
				Open:   true,
				Title:  locales.SetProfilesConfirmOverwriteTitle(name),
				Detail: locales.SetProfilesConfirmOverwriteDetail(),
				Action: locales.CommonSave(),
				Run:    func() { a.ProfileSave(name, true) },
			}
			return
		}
		if err != nil {
			a.toast(locales.ToastProfilesFailed(err.Error()))
			return
		}
		a.Ss.ProfileName = ""
		a.toast(locales.ToastProfileSaved(name))
		a.RefreshProfiles()
	})
}

// ProfileAskLoad inspects a profile and asks for confirmation with its
// summary and security warnings.
func (a *App) ProfileAskLoad(name, path string) {
	src := profile.Source{Name: name, Path: path}
	var res profile.InspectResult
	a.profileCall("profile.inspect", src, &res, func(err error) {
		if err != nil {
			a.toast(locales.ToastProfilesFailed(err.Error()))
			return
		}
		display := res.Name
		if display == "" {
			display = path
		}
		a.confirmProfileLoad(display, res, func() {
			a.doProfileLoad(&src, "profile.load")
		})
	})
}

// ProfileAskPrevious inspects the single previous-state restore point and
// asks to load it.
func (a *App) ProfileAskPrevious() {
	path := profile.PreviousPath()
	src := profile.Source{Path: path}
	var res profile.InspectResult
	a.profileCall("profile.inspect", src, &res, func(err error) {
		if err != nil {
			a.toast(locales.ToastProfilesFailed(err.Error()))
			return
		}
		a.confirmProfileLoad(locales.SetProfilesPrevious(), res, func() {
			a.doProfileLoad(nil, "profile.previous")
		})
	})
}

func profileYesNo(v bool) string {
	if v {
		return locales.CommonYes()
	}
	return locales.CommonNo()
}

func (a *App) confirmProfileLoad(name string, res profile.InspectResult, run func()) {
	warnings := strings.Join(res.Warnings, "\n")
	ask := &confirm.Ask{
		Open:   true,
		Title:  locales.SetProfilesConfirmLoadTitle(name),
		Detail: locales.SetProfilesConfirmLoadDetail(strconv.Itoa(res.Projects), strconv.Itoa(res.Sessions), strconv.Itoa(res.Panes), strconv.Itoa(res.Commands), strconv.Itoa(res.AgentSessions), res.Path, profileYesNo(res.HasSecrets), strconv.Itoa(res.Running), warnings),
		Action: locales.SetProfilesLoad(),
		Run:    run,
	}
	a.Ss.Confirm = ask
}

func (a *App) doProfileLoad(src *profile.Source, method string) {
	var res profile.LoadResult
	params := any(nil)
	if src != nil {
		params = profile.LoadParams{Source: *src}
	}
	a.profileCall(method, params, &res, func(err error) {
		if err != nil {
			a.toast(locales.ToastProfilesFailed(err.Error()))
			a.RefreshProfiles()
			return
		}
		if len(res.Warnings) > 0 {
			a.toast(locales.ToastProfileWarnings(strings.Join(res.Warnings, "; ")))
		} else {
			a.toast(locales.ToastProfileLoaded(strconv.Itoa(res.Sessions), strconv.Itoa(res.Panes)))
		}
		a.RefreshProfiles()
	})
}

// ProfileAskDelete asks before deleting a managed profile.
func (a *App) ProfileAskDelete(name string) {
	ask := &confirm.Ask{
		Open:    true,
		Title:   locales.SetProfilesConfirmDeleteTitle(name),
		Detail:  locales.SetProfilesConfirmDeleteDetail(),
		Action:  locales.SetProfilesDelete(),
		Destroy: true,
		Run: func() {
			var ok bool
			a.profileCall("profile.delete", profile.DeleteParams{Name: name}, &ok, func(err error) {
				if err != nil {
					a.toast(locales.ToastProfilesFailed(err.Error()))
					return
				}
				a.RefreshProfiles()
			})
		},
	}
	a.Ss.Confirm = ask
}

// ProfileImportDialog chooses a local profile file to import.
func (a *App) ProfileImportDialog() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.DialogWindow(), Title: locales.SetProfilesImport(), ButtonLabel: locales.CommonOpen(),
			Filters: []mygo.FileFilter{{Name: locales.PageProfiles(), Extensions: []string{"json"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		update := func(fn func()) {
			if a.loop == nil {
				fn()
				return
			}
			a.UpdateNow(fn)
		}
		update(func() { a.profileImportAsk(path) })
	}()
}

func (a *App) profileImportAsk(path string) {
	name := profile.NameFromPath(path)
	var res profile.InspectResult
	a.profileCall("profile.inspect", profile.Source{Path: path}, &res, func(err error) {
		if err != nil {
			a.toast(locales.ToastProfilesFailed(err.Error()))
			return
		}
		if res.Name != "" {
			name = res.Name
		}
		overwrite := false
		for _, p := range a.Ss.Profiles {
			if p.Name == name {
				overwrite = true
				break
			}
		}
		warnings := strings.Join(res.Warnings, "\n")
		a.Ss.Confirm = &confirm.Ask{
			Open:   true,
			Title:  locales.SetProfilesConfirmImportTitle(name),
			Detail: locales.SetProfilesConfirmImportDetail(path, strconv.Itoa(res.Projects), strconv.Itoa(res.Sessions), strconv.Itoa(res.Panes), strconv.Itoa(res.Commands), strconv.Itoa(res.AgentSessions), profileYesNo(res.HasSecrets), warnings),
			Action: locales.SetProfilesImport(),
			Run: func() {
				var meta profile.Meta
				a.profileCall("profile.import", profile.ImportParams{Path: path, Name: name, Overwrite: overwrite}, &meta, func(err error) {
					if err != nil {
						a.toast(locales.ToastProfilesFailed(err.Error()))
						return
					}
					a.toast(locales.ToastProfileImported(meta.Name))
					a.RefreshProfiles()
				})
			},
		}
	})
}

// ProfileExport warns when the profile carries secrets, then chooses a
// destination file and exports it.
func (a *App) ProfileExport(name string) {
	var res profile.InspectResult
	a.profileCall("profile.inspect", profile.Source{Name: name}, &res, func(err error) {
		if err != nil {
			a.toast(locales.ToastProfilesFailed(err.Error()))
			return
		}
		if res.HasSecrets {
			a.Ss.Confirm = &confirm.Ask{
				Open:   true,
				Title:  locales.SetProfilesConfirmExportSecretsTitle(name),
				Detail: locales.SetProfilesConfirmExportSecretsDetail(),
				Action: locales.SetProfilesExport(),
				Run:    func() { a.profileExportDialog(name) },
			}
			return
		}
		a.profileExportDialog(name)
	})
}

func (a *App) profileExportDialog(name string) {
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: a.DialogWindow(), Title: locales.SetProfilesExport(), ButtonLabel: locales.CommonSave(),
			DefaultPath: name + profile.Ext,
			Filters:     []mygo.FileFilter{{Name: locales.PageProfiles(), Extensions: []string{"json"}}},
		})
		if err != nil || path == "" {
			return
		}
		fn := func() {
			var ok bool
			a.profileCall("profile.export", profile.ExportParams{Name: name, Path: path, Overwrite: true}, &ok, func(err error) {
				if err != nil {
					a.toast(locales.ToastProfilesFailed(err.Error()))
					return
				}
				a.toast(locales.ToastProfileExported(path))
			})
		}
		if a.loop == nil {
			fn()
			return
		}
		a.UpdateNow(fn)
	}()
}

// ProfileRename renames a managed profile.
func (a *App) ProfileRename(oldName, newName string) {
	var ok bool
	a.profileCall("profile.rename", profile.RenameParams{From: oldName, To: newName}, &ok, func(err error) {
		if err != nil {
			a.toast(locales.ToastProfilesFailed(err.Error()))
			return
		}
		a.RefreshProfiles()
	})
}

// prepareProfileReload applies the files a profile wrote, before its new
// state arrives. The selection and terminal attachment happen when the
// state does, so loading old prefs are never saved over the new ones.
func (a *App) prepareProfileReload() {
	a.Prefs = prefs.Load()
	s := settings.Load()
	remote.SetRelay(s.TailcatRelay)
	a.apply(s, false)
	a.Selected = a.Prefs.Selected
	a.profilePending = true
	if a.Plugins != nil {
		_ = a.reloadPlugins(false)
	}
	if a.SetWin != nil {
		a.SetWin.Invalidate()
	}
	if a.Win != nil {
		a.Win.Invalidate()
	}
	a.RefreshProfiles()
}

// reloadProfile is the whole reload, for a caller that already has the new
// state in a.St.
func (a *App) reloadProfile() {
	a.prepareProfileReload()
	a.profilePending = false
	if a.session(a.Selected) == nil {
		a.ReselectNow()
	} else {
		a.selectSession(a.Selected)
	}
}
