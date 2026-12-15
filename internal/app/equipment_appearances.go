package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/jinghaihan/xbde-save-editor/internal/catalog"
	"github.com/jinghaihan/xbde-save-editor/internal/save"
)

type appearanceFilters struct {
	query string
	slot  int
}

func (a *App) characterAppearances(c *ui.Context, id int) {
	if a.Session == nil || id == 0 || !a.Save.CampaignSupported() {
		a.note(c, "Unavailable")
		return
	}
	selection := save.CharacterAppearances(id)
	if selection.Len() == 0 {
		a.note(c, "Unavailable")
		return
	}
	if _, ok := a.Session.Appearances(selection); !ok {
		a.note(c, "SystemSaveRequired")
		return
	}
	f := &a.appearanceFilters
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
	})

	type group struct {
		items   []save.Appearance
		checked int
	}
	groups := make([]group, len(save.SlotNames))
	query := strings.ToLower(strings.TrimSpace(f.query))
	shown, checked := 0, 0
	// Counts include all visible checks. Select all can only change new ones.
	editable := selection.Filter(func(item save.Appearance) bool {
		if f.slot != 0 && item.Slot+1 != f.slot {
			return false
		}
		if query != "" && !strings.Contains(strings.ToLower(catalog.Appearance(a.Language, item.Name)+" "+item.Name), query) {
			return false
		}
		g := &groups[item.Slot]
		g.items = append(g.items, item)
		shown++
		saved := a.Session.AppearanceUnlocked(item)
		if saved || a.Session.AppearancePending(item) {
			g.checked++
			checked++
		}
		return !saved
	})
	count := func(n, total int) string {
		return fmt.Sprintf("%s %d / %d", a.T("AppearanceChecked"), n, total)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
		state := ui.CheckOff
		if shown > 0 && checked == shown {
			state = ui.CheckOn
		} else if checked > 0 {
			state = ui.CheckMixed
		}
		if ui.CheckboxState(c, &state, a.T("SelectAllAppearances")).Disabled(editable.Len() == 0).Changed() {
			a.checkAppearances(editable, state == ui.CheckOn)
		}
		ui.Column(c).Grow(1)
		if shown > 0 {
			ui.Text(c, save.CharacterName(id, a.Language)+" · "+count(checked, shown)).TextColor(c.Theme().TextMuted)
		}
	})
	scroll := c.Key(id).Key(query).Key(f.slot)
	a.scroll(scroll, func() {
		for slot, g := range groups {
			if len(g.items) == 0 {
				continue
			}
			key := save.SlotNames[slot]
			a.card(scroll.Key(slot), key).Padding(14, 16).Gap(10).Children(func() {
				a.heading(c, key, count(g.checked, len(g.items)))
				ui.Divider(c)
				tracks := []ui.Track{ui.Fr(1), ui.Fr(1)}
				if width, _ := c.Size(); width < 1000 {
					tracks = tracks[:1]
				}
				ui.Grid(c.Key(slot)).ColumnTracks(tracks...).Gap(12).Children(func() {
					for _, item := range g.items {
						saved := a.Session.AppearanceUnlocked(item)
						checked := saved || a.Session.AppearancePending(item)
						label := catalog.Appearance(a.Language, item.Name)
						box := ui.Checkbox(c.Key(slot).Key(item.Name), &checked, label).Label(a.T(key) + " · " + label).Disabled(saved)
						if box.Changed() && !saved {
							a.checkAppearances(item.Only(), checked)
						}
					}
				})
			})
		}
		if shown == 0 {
			a.note(c, "NoAppearances")
		}
	})
}

func (a *App) checkAppearances(selection save.AppearanceSelection, checked bool) {
	a.Status = ""
	if checked {
		if err := a.Session.StageAppearances(selection); err != nil {
			a.Status = err.Error()
		}
	} else {
		a.Session.UndoAppearances(selection)
	}
}
