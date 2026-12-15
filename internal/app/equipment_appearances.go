package app

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"github.com/jinghaihan/xbde-save-editor/internal/save"
)

func appearanceAction(p save.AppearanceProgress) string {
	if p.System < p.Total {
		return "UnlockAppearances"
	}
	if p.Current < p.Total {
		return "SyncAppearances"
	}
	return "AppearancesComplete"
}

func (a *App) equipmentAppearances(c *ui.Context) {
	if a.Session == nil || !a.Save.CampaignSupported() {
		return
	}
	p, available := a.Session.Appearances()
	a.card(c.Key("appearances"), "EquipmentAppearances").Padding(12, editorAppearance.CardPadding).Children(func() {
		ui.Row(c).MinHeight(30).Gap(20).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.T("EquipmentAppearances")).Bold()
			if !available {
				ui.Text(c, a.T("SystemSaveRequired")).Grow(1).Basis(0).TextColor(c.Theme().TextMuted)
				return
			}
			ui.Row(c).Grow(1).Basis(0).MinWidth(0).Wrap().Gap(16).Children(func() {
				count := func(label string, value int) {
					ui.Text(c, fmt.Sprintf("%s  %d / %d", a.T(label), value, p.Total)).TextColor(c.Theme().TextMuted)
				}
				count("SystemSave", p.System)
				count("CurrentSave", p.Current)
			})
			action := appearanceAction(p)
			if action == "AppearancesComplete" {
				a.note(c, action)
				return
			}
			a.button(c, action, func() {
				if a.ApplyPending("") != nil {
					return
				}
				if a.Session.Changed() {
					a.Status = a.T("SaveBeforeUnlock")
					return
				}
				a.confirmAppearances = true
			})
		})
	})
}

func (a *App) appearanceDialog(c *ui.Context) {
	if !a.confirmAppearances {
		return
	}
	p, _ := a.Session.Appearances()
	files := filepath.Base(a.Session.Path)
	if p.Current == p.Total {
		files = "bfssystem.sav"
	} else if p.System < p.Total {
		files += " + bfssystem.sav"
	}
	message := replaceFormat(a.T("AppearanceConfirmation"), files)
	if ui.AlertDialog(c.Key("appearances"), &a.confirmAppearances, a.T(appearanceAction(p)), message, a.T("BackupAndSave"), a.T("Cancel")) == 0 {
		backup, err := a.Session.UnlockAppearances()
		if err != nil {
			a.Status = err.Error()
			return
		}
		a.Status = replaceFormat(a.T("AppearanceBackup"), filepath.Base(backup))
	}
}
