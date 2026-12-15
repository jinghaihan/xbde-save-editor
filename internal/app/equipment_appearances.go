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
	a.card(c.Key("appearances"), "EquipmentAppearances").Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, a.T("EquipmentAppearances")).Bold()
				if !available {
					a.note(c, "SystemSaveRequired")
					return
				}
				ui.Text(c, fmt.Sprintf("%s  %d / %d     %s  %d / %d", a.T("SystemSave"), p.System, p.Total,
					a.T("CurrentSave"), p.Current, p.Total)).TextColor(c.Theme().TextMuted)
			})
			if !available {
				return
			}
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
