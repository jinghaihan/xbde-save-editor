package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jinghaihan/xbde-save-editor/internal/catalog"
	"github.com/jinghaihan/xbde-save-editor/internal/save"
)

type appearanceFilters struct {
	query      string
	slot       int
	lockedOnly bool
}

type appearancePrompt struct {
	title     string
	selection save.AppearanceSelection
}

func (a *App) unlockOneButton(c *ui.Context) ui.Element {
	label := a.T("UnlockOne")
	t := c.Theme()
	button := ui.ButtonBase(c).Label(label).Padding(6, 12).MinHeight(30).Radius(t.Radius)
	switch {
	case button.Pressed():
		button.Background(t.SurfacePressed)
	case button.Hovered():
		button.Background(t.SurfaceHover)
	}
	button.Children(func() { ui.Text(c, label).SingleLine().TextColor(t.Accent) })
	return button
}

func (a *App) allAppearanceAction(c *ui.Context) {
	all := save.AllAppearances()
	p, ok := a.Session.Appearances(all)
	if !ok || p.System == p.Total {
		return
	}
	label := a.T("UnlockAllAppearances")
	if ui.Button(c, label).Clicked() {
		a.requestAppearance(label, all)
	}
}

func (a *App) characterAppearances(c *ui.Context, id int) {
	if a.Session == nil || id == 0 || !a.Save.CampaignSupported() {
		a.note(c, "Unavailable")
		return
	}
	selection := save.CharacterAppearances(id)
	items := selection.Items()
	if len(items) == 0 {
		a.note(c, "Unavailable")
		return
	}
	p, ok := a.Session.Appearances(selection)
	if !ok {
		a.note(c, "SystemSaveRequired")
		return
	}
	name := save.CharacterName(id, a.Language)
	f := &a.appearanceFilters
	ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, name).Bold()
		ui.Text(c, fmt.Sprintf("%s  %d / %d", a.T("AppearanceUnlocked"), p.System, p.Total)).TextColor(c.Theme().TextMuted).Grow(1)
		label := replaceFormat(a.T("UnlockCharacterAppearances"), name)
		if p.System == p.Total {
			if p.Current == p.Total {
				return
			}
			label = replaceFormat(a.T("SyncCharacterAppearances"), name)
		}
		if ui.Button(c, label).Clicked() {
			a.requestAppearance(label, selection)
		}
	})
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
			ui.SearchField(c, &f.query).Placeholder(a.T("SearchAppearances")).Label(a.T("SearchAppearances"))
		})
		slots := []string{a.T("AllSlots")}
		for _, slot := range save.SlotNames {
			slots = append(slots, a.T(slot))
		}
		selected := slots[f.slot]
		if ui.Select(c, &selected, slots).Label(a.T("AllSlots")).Changed() {
			for i, slot := range slots {
				if slot == selected {
					f.slot = i
				}
			}
		}
		ui.Checkbox(c, &f.lockedOnly, a.T("LockedOnly"))
	})
	query := strings.ToLower(strings.TrimSpace(f.query))
	scroll := c.Key(id).Key(query).Key(f.slot).Key(f.lockedOnly)
	a.scroll(scroll, func() {
		shown := 0
		for slot, key := range save.SlotNames {
			if f.slot != 0 && f.slot != slot+1 {
				continue
			}
			var matches []save.Appearance
			var unlocked, total int
			for _, item := range items {
				if item.Slot != slot {
					continue
				}
				total++
				if a.Session.AppearanceUnlocked(item) {
					unlocked++
					if f.lockedOnly {
						continue
					}
				}
				label := catalog.Appearance(a.Language, item.Name)
				if query != "" && !strings.Contains(strings.ToLower(label+" "+item.Name), query) {
					continue
				}
				matches = append(matches, item)
			}
			if len(matches) == 0 {
				continue
			}
			shown += len(matches)
			a.card(scroll.Key(slot), key).Padding(14, 16).Gap(10).Children(func() {
				a.heading(c, key, fmt.Sprintf("%d / %d", unlocked, total))
				ui.Divider(c)
				cols := 2
				if width, _ := c.Size(); width < 1000 {
					cols = 1
				}
				tracks := []ui.Track{ui.Fr(1), ui.Fr(1)}
				ui.Grid(c.Key(slot)).ColumnTracks(tracks[:cols]...).Gap(8).Children(func() {
					for i, item := range matches {
						rowKey := c.Key(slot).Key(item.Name)
						row := ui.Row(rowKey).MinWidth(0).MinHeight(30).Gap(8).AlignItems(ui.Center)
						if cols == 2 {
							if i%2 == 0 {
								row.PaddingEnd(16)
							} else {
								row.PaddingStart(16)
							}
						}
						row.Children(func() { a.appearanceRow(rowKey, item) })
					}
				})
			})
		}
		if shown == 0 {
			a.note(c, "NoAppearances")
		}
	})
}

func (a *App) appearanceRow(c *ui.Context, item save.Appearance) {
	label := catalog.Appearance(a.Language, item.Name)
	ui.Text(c, label).Grow(1).Basis(0).MinWidth(0)
	if a.Session.AppearanceUnlocked(item) {
		a.note(c, "AppearanceUnlocked")
		return
	}
	title := strings.Join([]string{save.CharacterName(item.CharacterID, a.Language), a.T(save.SlotNames[item.Slot]), label}, " · ")
	if a.unlockOneButton(c).Label(a.T("UnlockOne") + " " + title).Clicked() {
		a.requestAppearance(title, item.Only())
	}
}

func (a *App) requestAppearance(title string, selection save.AppearanceSelection) {
	if a.ApplyPending("") != nil {
		return
	}
	if a.Session.Changed() {
		a.Status = a.T("SaveBeforeUnlock")
		return
	}
	a.appearancePrompt = &appearancePrompt{title, selection}
}

func (a *App) appearanceDialog(c *ui.Context) {
	prompt := a.appearancePrompt
	if prompt == nil {
		return
	}
	p, ok := a.Session.Appearances(prompt.selection)
	if !ok {
		a.appearancePrompt = nil
		return
	}
	files := filepath.Base(a.Session.Path)
	if p.Current == p.Total {
		files = "bfssystem.sav"
	} else if p.System < p.Total {
		files += " + bfssystem.sav"
	}
	message := replaceFormat(a.T("AppearanceConfirmation"), files)
	open := true
	choice := ui.AlertDialog(c.Key("appearances"), &open, prompt.title, message, a.T("BackupAndSave"), a.T("Cancel"))
	if !open {
		a.appearancePrompt = nil
	}
	if choice == 0 {
		backup, err := a.Session.UnlockAppearances(prompt.selection)
		if err != nil {
			a.Status = err.Error()
			return
		}
		a.Status = replaceFormat(a.T("AppearanceBackup"), filepath.Base(backup))
	}
}
