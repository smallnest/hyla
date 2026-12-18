package settings

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"hyla/internal/profile"
	"hyla/internal/ui/confirm"
	"hyla/internal/ui/controls"
	"hyla/internal/ui/settings/kit"
	"hyla/internal/ui/style"
	"hyla/internal/ui/theme"
	"hyla/locales"
)

func profileExists(list []profile.Meta, name string) bool {
	for _, p := range list {
		if p.Name == name {
			return true
		}
	}
	return false
}

func profileDetail(p profile.Meta) string {
	if p.Error != "" {
		return p.Error
	}
	when := time.UnixMilli(p.SavedAt).Format("2006-01-02 15:04")
	return fmt.Sprintf("%s · %d sessions · %d panes · %d projects", when, p.Sessions, p.Panes, p.Projects)
}

func profilesPage(x App, c *ui.Context, pal *theme.Palette) {
	ss := x.SettingsState()
	kit.Group(c, pal, locales.PageProfiles(), locales.SetProfilesDetail(), func() {
		kit.Row(c, pal, locales.SetProfilesSave(), locales.SetProfilesSecretsNote(), func() {
			controls.TextField(c, "profile-name", &ss.ProfileName, locales.SetProfilesNamePlaceholder(), 180, pal)
			if style.Button(c, "profile-save", locales.SetProfilesSave(), "", false, pal) {
				name := strings.TrimSpace(ss.ProfileName)
				if name == "" {
					return
				}
				if profileExists(x.Profiles(), name) {
					ss.Confirm = &confirm.Ask{
						Open:   true,
						Title:  locales.SetProfilesConfirmOverwriteTitle(name),
						Detail: locales.SetProfilesConfirmOverwriteDetail(),
						Action: locales.CommonSave(),
						Run:    func() { x.ProfileSave(name, true) },
					}
					return
				}
				x.ProfileSave(name, false)
			}
		})
		ui.Row(c.Key("profile-file-actions")).Padding(11, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			if style.Button(c, "profile-import", locales.SetProfilesImport(), "", false, pal) {
				x.ProfileImportDialog()
			}
			if style.Button(c, "profile-previous", locales.SetProfilesPrevious(), "", false, pal) {
				x.ProfileAskPrevious()
			}
		})
	})
	list := x.Profiles()
	if len(list) == 0 {
		kit.Group(c, pal, "", locales.SetProfilesEmpty(), nil)
		return
	}
	kit.Group(c, pal, "", "", func() {
		for _, p := range list {
			name := p.Name
			if ss.ProfileRename == name {
				kit.Row(c, pal, name, profileDetail(p), func() {
					controls.TextField(c, "profile-rename", &ss.ProfileRenameBuf, locales.SetProfilesNamePlaceholder(), 140, pal)
					if style.Button(c, "profile-rename-save", locales.CommonSave(), "", true, pal) {
						newName := strings.TrimSpace(ss.ProfileRenameBuf)
						ss.ProfileRename, ss.ProfileRenameBuf = "", ""
						if newName != "" && newName != name {
							x.ProfileRename(name, newName)
						}
					}
					if style.Button(c, "profile-rename-cancel", locales.CommonCancel(), "", false, pal) {
						ss.ProfileRename, ss.ProfileRenameBuf = "", ""
					}
				})
				continue
			}
			kit.Row(c, pal, name, profileDetail(p), func() {
				if p.Error == "" {
					if style.Button(c, "profile-load-"+name, locales.SetProfilesLoad(), "", false, pal) {
						x.ProfileAskLoad(name, "")
					}
					if style.Button(c, "profile-export-"+name, locales.SetProfilesExport(), "", false, pal) {
						x.ProfileExport(name)
					}
					if style.Button(c, "profile-rename-"+name, locales.SetProfilesRename(), "", false, pal) {
						ss.ProfileRename, ss.ProfileRenameBuf = name, name
					}
				}
				if style.Button(c, "profile-delete-"+name, locales.SetProfilesDelete(), "", false, pal) {
					x.ProfileAskDelete(name)
				}
			})
		}
	})
}
