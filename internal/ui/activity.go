package ui

import (
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/rootxtrem3/VaultKey_Companion/internal/uistate"
)

type activityPage struct {
	root       *gtk.Box
	controller *uistate.Controller
	list       *gtk.Box
	empty      *gtk.Label
	snapshot   uistate.Snapshot
}

func newActivityPage(controller *uistate.Controller) *activityPage {
	p := &activityPage{controller: controller}
	p.root = gtk.NewBox(gtk.OrientationVertical, 0)
	p.root.AddCSSClass("page")
	header, actions := pageHeader("Activity", "Local session actions. Secret values are never recorded.")
	clear := gtk.NewButtonWithLabel("Clear")
	clear.ConnectClicked(controller.ClearActivity)
	actions.Append(clear)
	p.root.Append(header)
	p.root.Append(separator())
	scroll := gtk.NewScrolledWindow()
	scroll.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	scroll.SetVExpand(true)
	p.list = gtk.NewBox(gtk.OrientationVertical, 0)
	p.list.SetMarginStart(24)
	p.list.SetMarginEnd(24)
	p.list.SetMarginTop(16)
	p.list.SetMarginBottom(24)
	p.empty = label("No recent activity", "empty-title")
	p.empty.SetHAlign(gtk.AlignCenter)
	p.list.Append(p.empty)
	scroll.SetChild(p.list)
	p.root.Append(scroll)
	return p
}

func (p *activityPage) Widget() gtk.Widgetter { return p.root }

func (p *activityPage) Update(snapshot uistate.Snapshot) {
	if len(snapshot.Activity) == len(p.snapshot.Activity) && len(snapshot.Activity) > 0 && snapshot.Activity[0] == p.snapshot.Activity[0] {
		return
	}
	p.snapshot = snapshot
	clearBox(p.list)
	if len(snapshot.Activity) == 0 {
		p.list.Append(p.empty)
		return
	}
	for _, event := range snapshot.Activity {
		row := gtk.NewBox(gtk.OrientationHorizontal, 12)
		row.AddCSSClass("activity-row")
		node := label("●", "activity-ok")
		if !event.OK {
			node.SetLabel("●")
			node.SetCSSClasses([]string{"activity-error"})
		}
		row.Append(node)
		when := label(event.At.Format("15:04:05 UTC"), "mono field-muted")
		row.Append(when)
		method := label(event.Method, "mono field-value")
		method.SetHExpand(true)
		row.Append(method)
		if event.Code != "" {
			row.Append(label(event.Code, "warning"))
		} else if event.OK {
			row.Append(label("OK", "success"))
		} else {
			row.Append(label("Failed", "error-text"))
		}
		p.list.Append(row)
	}
}
