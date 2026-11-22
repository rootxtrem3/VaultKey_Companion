package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/rootxtrem3/VaultKey_Companion/internal/uistate"
	"github.com/rootxtrem3/VaultKey_Companion/pkg/vaultkey"
)

type authenticatorPage struct {
	root       *gtk.Box
	controller *uistate.Controller
	parent     *gtk.Window

	search *gtk.SearchEntry
	add    *gtk.Button
	list   *gtk.ListBox
	stack  *gtk.Stack
	empty  *gtk.Box
	count  *gtk.Label
	status *gtk.Label

	detailTitle *gtk.Label
	otp         *gtk.Label
	progress    *gtk.ProgressBar
	timing      *gtk.Label
	detail      *fieldGrid
	delete      *gtk.Button
	notice      *gtk.Label
	copyCode    *gtk.Button
	refreshCode *gtk.Button
	showSecret  *gtk.Button
	copySecret  *gtk.Button

	rows          []vaultkey.TOTPSummary
	selected      *vaultkey.TOTPSummary
	revision      uint64
	snap          uistate.Snapshot
	searchTimer   glib.SourceHandle
	simDetail     *vaultkey.SimulatorTOTPDetail
	simFetched    time.Time
	secretShown   bool
	detailLoading bool
}

func newAuthenticatorPage(controller *uistate.Controller, parent *gtk.Window) *authenticatorPage {
	page := &authenticatorPage{
		controller: controller,
		parent:     parent,
	}
	root := gtk.NewBox(gtk.OrientationVertical, 0)
	root.AddCSSClass("page")
	page.root = root

	header, actions := pageHeader(
		"Authenticator",
		"TOTP labels are managed here; codes are generated and displayed only by the VaultKey.",
	)
	page.count = label("", "page-subtitle")
	page.count.SetVAlign(gtk.AlignCenter)
	actions.Append(page.count)
	root.Append(header)
	root.Append(separator())

	paned := gtk.NewPaned(gtk.OrientationHorizontal)
	paned.SetVExpand(true)
	paned.SetPosition(380)
	paned.SetResizeStartChild(true)
	paned.SetShrinkStartChild(true)

	listPane := gtk.NewBox(gtk.OrientationVertical, 0)
	listPane.AddCSSClass("list-pane")
	listPane.SetSizeRequest(340, -1)
	toolbar := gtk.NewBox(gtk.OrientationHorizontal, 8)
	toolbar.SetMarginStart(16)
	toolbar.SetMarginEnd(16)
	toolbar.SetMarginTop(12)
	toolbar.SetMarginBottom(10)
	page.search = gtk.NewSearchEntry()
	page.search.SetPlaceholderText("Search issuer or account")
	page.search.SetHExpand(true)
	page.search.ConnectSearchChanged(page.queueSearch)
	toolbar.Append(page.search)
	page.add = gtk.NewButtonWithLabel("Add")
	page.add.AddCSSClass("primary")
	page.add.ConnectClicked(page.showAddDialog)
	toolbar.Append(page.add)
	listPane.Append(toolbar)
	page.status = label("", "page-subtitle")
	page.status.SetMarginStart(18)
	page.status.SetMarginEnd(18)
	page.status.SetMarginBottom(8)
	page.status.SetWrap(true)
	page.status.SetVisible(false)
	listPane.Append(page.status)

	columns := gtk.NewGrid()
	columns.SetColumnSpacing(12)
	columns.SetMarginStart(18)
	columns.SetMarginEnd(18)
	columns.SetMarginBottom(6)
	issuerHeading := label("Issuer", "field-label")
	issuerHeading.SetHExpand(true)
	accountHeading := label("Account", "field-label")
	accountHeading.SetSizeRequest(150, -1)
	columns.Attach(issuerHeading, 0, 0, 1, 1)
	columns.Attach(accountHeading, 1, 0, 1, 1)
	listPane.Append(columns)
	listPane.Append(separator())

	page.list = gtk.NewListBox()
	page.list.SetSelectionMode(gtk.SelectionSingle)
	page.list.SetActivateOnSingleClick(true)
	page.list.ConnectRowSelected(page.selectRow)
	listScroller := gtk.NewScrolledWindow()
	listScroller.SetPolicy(gtk.PolicyAutomatic, gtk.PolicyAutomatic)
	listScroller.SetChild(page.list)

	page.empty = gtk.NewBox(gtk.OrientationVertical, 5)
	page.empty.SetHAlign(gtk.AlignCenter)
	page.empty.SetVAlign(gtk.AlignCenter)
	page.empty.SetVExpand(true)
	page.empty.Append(label("No authenticator labels", "empty-title"))
	page.empty.Append(label("Connect and authorize the device, or add a TOTP URI.", "empty-detail"))

	page.stack = gtk.NewStack()
	page.stack.SetVExpand(true)
	page.stack.SetHhomogeneous(false)
	page.stack.SetVhomogeneous(false)
	page.stack.SetTransitionType(gtk.StackTransitionTypeNone)
	page.stack.AddNamed(listScroller, "list")
	page.stack.AddNamed(page.empty, "empty")
	page.stack.SetVisibleChildName("empty")
	listPane.Append(page.stack)
	paned.SetStartChild(listPane)

	paned.SetEndChild(page.buildDetailPane())
	root.Append(paned)
	return page
}

func (p *authenticatorPage) buildDetailPane() *gtk.Box {
	pane := gtk.NewBox(gtk.OrientationVertical, 0)
	pane.AddCSSClass("detail-pane")
	pane.SetSizeRequest(250, -1)

	content := gtk.NewBox(gtk.OrientationVertical, 10)
	p.detailTitle = label("Select an authenticator", "page-title")
	p.detailTitle.SetWrap(true)
	content.Append(p.detailTitle)

	p.otp = label("— — —   — — —", "mono")
	p.otp.AddCSSClass("muted")
	p.otp.SetSelectable(true)
	content.Append(p.otp)

	p.progress = gtk.NewProgressBar()
	p.progress.SetFraction(0)
	p.progress.SetShowText(false)
	p.progress.SetSizeRequest(-1, 5)
	content.Append(p.progress)

	p.timing = label("OTP timing unavailable", "page-subtitle")
	p.timing.SetWrap(true)
	content.Append(p.timing)

	p.detail = newFieldGrid()
	p.detail.add("id", "Entry ID", "—")
	p.detail.add("issuer", "Issuer", "—")
	p.detail.add("account", "Account", "—")
	p.detail.add("algorithm", "Algorithm", "Not exposed by protocol v1")
	p.detail.add("digits", "Digits", "Not exposed by protocol v1")
	p.detail.add("period", "Period", "Not exposed by protocol v1")
	p.detail.add("secret", "Secret", "Not exposed by protocol v1")
	p.detail.add("created", "Created", "Not exposed by protocol v1")
	content.Append(p.detail.grid)

	p.notice = label(
		"Protocol v1 does not return TOTP secrets or generated codes. No code is calculated or fabricated by the companion.",
		"page-subtitle",
	)
	p.notice.SetWrap(true)
	content.Append(p.notice)

	actions := gtk.NewGrid()
	actions.SetColumnSpacing(6)
	actions.SetRowSpacing(6)
	actions.SetColumnHomogeneous(true)
	p.refreshCode = gtk.NewButtonWithLabel("Refresh code")
	p.copyCode = gtk.NewButtonWithLabel("Copy code")
	p.showSecret = gtk.NewButtonWithLabel("Show secret")
	p.copySecret = gtk.NewButtonWithLabel("Copy secret")
	for _, button := range []*gtk.Button{p.refreshCode, p.copyCode, p.showSecret, p.copySecret} {
		button.SetSensitive(false)
		button.SetHExpand(true)
		button.SetTooltipText("Available only from the explicit host simulator")
	}
	p.refreshCode.ConnectClicked(p.loadSimulatorDetail)
	p.copyCode.ConnectClicked(func() {
		if p.simDetail != nil {
			copyText(p.simDetail.Code)
		}
	})
	p.showSecret.ConnectClicked(func() {
		if p.simDetail == nil {
			return
		}
		p.secretShown = !p.secretShown
		p.renderSecret()
	})
	p.copySecret.ConnectClicked(func() {
		if p.simDetail != nil {
			copyText(p.simDetail.Secret)
		}
	})
	actions.Attach(p.refreshCode, 0, 0, 1, 1)
	actions.Attach(p.copyCode, 1, 0, 1, 1)
	actions.Attach(p.showSecret, 0, 1, 1, 1)
	actions.Attach(p.copySecret, 1, 1, 1, 1)
	content.Append(actions)
	content.Append(separator())

	p.delete = gtk.NewButtonWithLabel("Delete")
	p.delete.AddCSSClass("danger")
	p.delete.SetHExpand(true)
	p.delete.ConnectClicked(p.confirmDelete)
	content.Append(p.delete)

	scroller := gtk.NewScrolledWindow()
	scroller.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	scroller.SetVExpand(true)
	scroller.SetChild(content)
	pane.Append(scroller)
	return pane
}

func (p *authenticatorPage) Widget() gtk.Widgetter { return p.root }

func (p *authenticatorPage) FocusSearch() { p.search.GrabFocus() }

func (p *authenticatorPage) Update(snapshot uistate.Snapshot) {
	p.snap = snapshot
	authorized := snapshot.State == uistate.Authenticated && !snapshot.Disconnecting
	if !snapshot.Simulated || !authorized {
		hadDetail := p.simDetail != nil
		p.clearSimulatorDetail()
		if hadDetail {
			p.renderSelection()
		}
	}
	p.search.SetSensitive(authorized)
	p.add.SetSensitive(authorized)
	p.add.SetTooltipText(actionAuthorizationTooltip(snapshot.State))

	if snapshot.ListRevision != p.revision {
		p.revision = snapshot.ListRevision
		p.rebuild(p.filteredEntries())
	}
	p.count.SetLabel(fmt.Sprintf("%d entries", snapshot.TOTPTotal))
	p.updateStatus(snapshot)
	p.delete.SetSensitive(authorized && p.selected != nil)
	if !snapshot.State.DeviceOpen() && p.selected != nil {
		p.selected = nil
		p.renderSelection()
	}
	p.renderTiming(snapshot)
	p.updateDetailActions()
}

func (p *authenticatorPage) updateStatus(snapshot uistate.Snapshot) {
	p.status.RemoveCSSClass("error-text")
	p.status.RemoveCSSClass("secondary")
	if snapshot.Listing {
		p.status.SetLabel("Loading authenticator labels…")
		p.status.AddCSSClass("secondary")
		p.status.SetVisible(true)
		return
	}
	if snapshot.Error != nil {
		p.status.SetLabel(snapshot.Error.Message)
		p.status.AddCSSClass("error-text")
		p.status.SetVisible(true)
		return
	}
	p.status.SetVisible(false)
}

func (p *authenticatorPage) queueSearch() {
	if p.searchTimer != 0 {
		glib.SourceRemove(p.searchTimer)
	}
	p.searchTimer = glib.TimeoutAdd(120, func() {
		p.searchTimer = 0
		p.rebuild(p.filteredEntries())
	})
}

func (p *authenticatorPage) filteredEntries() []vaultkey.TOTPSummary {
	query := strings.ToLower(strings.TrimSpace(p.search.Text()))
	if query == "" {
		return p.snap.TOTP
	}
	result := make([]vaultkey.TOTPSummary, 0, len(p.snap.TOTP))
	for _, entry := range p.snap.TOTP {
		if strings.Contains(strings.ToLower(entry.Issuer), query) ||
			strings.Contains(strings.ToLower(entry.Account), query) {
			result = append(result, entry)
		}
	}
	return result
}

func (p *authenticatorPage) rebuild(entries []vaultkey.TOTPSummary) {
	selectedID := uint32(0)
	if p.selected != nil {
		selectedID = p.selected.ID
	}
	p.selected = nil
	p.clearSimulatorDetail()
	p.rows = append(p.rows[:0], entries...)
	p.list.RemoveAll()
	var selectedRow *gtk.ListBoxRow
	for _, entry := range entries {
		row := gtk.NewListBoxRow()
		grid := gtk.NewGrid()
		grid.SetColumnSpacing(12)
		grid.SetMarginStart(18)
		grid.SetMarginEnd(18)
		grid.SetMarginTop(8)
		grid.SetMarginBottom(8)
		issuer := ellipsize(label(entry.Issuer, "field-value"))
		account := ellipsize(label(entry.Account, "field-label"))
		account.SetSizeRequest(150, -1)
		grid.Attach(issuer, 0, 0, 1, 1)
		grid.Attach(account, 1, 0, 1, 1)
		row.SetChild(grid)
		p.list.Append(row)
		if entry.ID == selectedID {
			selectedRow = row
		}
	}
	if len(entries) == 0 {
		p.stack.SetVisibleChildName("empty")
		p.renderSelection()
		return
	}
	p.stack.SetVisibleChildName("list")
	if selectedRow != nil {
		p.list.SelectRow(selectedRow)
	} else {
		p.renderSelection()
	}
}

func (p *authenticatorPage) selectRow(row *gtk.ListBoxRow) {
	if row == nil {
		p.selected = nil
		p.clearSimulatorDetail()
		p.renderSelection()
		return
	}
	index := row.Index()
	if index < 0 || index >= len(p.rows) {
		return
	}
	entry := p.rows[index]
	entryCopy := entry
	p.selected = &entryCopy
	p.clearSimulatorDetail()
	p.renderSelection()
	p.loadSimulatorDetail()
}

func (p *authenticatorPage) renderSelection() {
	if p.selected == nil {
		p.detailTitle.SetLabel("Select an authenticator")
		p.detail.set("id", "—")
		p.detail.set("issuer", "—")
		p.detail.set("account", "—")
		p.detail.set("algorithm", "Not exposed by protocol v1")
		p.detail.set("digits", "Not exposed by protocol v1")
		p.detail.set("period", "Not exposed by protocol v1")
		p.detail.set("secret", "Not exposed by protocol v1")
		p.detail.set("created", "Not exposed by protocol v1")
		p.delete.SetSensitive(false)
		p.updateDetailActions()
		return
	}
	p.detailTitle.SetLabel(p.selected.Issuer)
	p.detail.set("id", fmt.Sprintf("%d", p.selected.ID))
	p.detail.set("issuer", p.selected.Issuer)
	p.detail.set("account", p.selected.Account)
	p.detail.set("algorithm", "Not exposed by protocol v1")
	p.detail.set("digits", "Not exposed by protocol v1")
	p.detail.set("period", "Not exposed by protocol v1")
	p.detail.set("secret", "Not exposed by protocol v1")
	p.detail.set("created", "Not exposed by protocol v1")
	if p.snap.Simulated && p.snap.State == uistate.Authenticated {
		if p.simDetail == nil {
			for _, key := range []string{"algorithm", "digits", "period", "secret", "created"} {
				p.detail.set(key, "Loading simulated value…")
			}
		} else {
			p.detail.set("algorithm", p.simDetail.Algorithm)
			p.detail.set("digits", fmt.Sprintf("%d", p.simDetail.Digits))
			p.detail.set("period", fmt.Sprintf("%d seconds", p.simDetail.Period))
			p.detail.set("created", simulatorTime(p.simDetail.CreatedAt))
			p.renderSecret()
		}
	}
	p.delete.SetSensitive(p.snap.State == uistate.Authenticated && !p.snap.Disconnecting)
	p.updateDetailActions()
}

func (p *authenticatorPage) renderTiming(snapshot uistate.Snapshot) {
	if snapshot.Simulated && p.simDetail != nil && p.selected != nil &&
		p.simDetail.ID == p.selected.ID {
		remaining := int(p.simDetail.Remaining) - int(time.Since(p.simFetched).Seconds())
		if remaining < 0 {
			remaining = 0
		}
		if p.simDetail.Period > 0 && remaining > int(p.simDetail.Period) {
			remaining = int(p.simDetail.Period)
		}
		p.otp.SetLabel(formatOTP(p.simDetail.Code))
		p.otp.RemoveCSSClass("muted")
		if p.simDetail.Period > 0 {
			p.progress.SetFraction(float64(remaining) / float64(p.simDetail.Period))
		}
		p.timing.SetLabel(fmt.Sprintf("%d seconds remaining · generated by firmware simulator", remaining))
		p.timing.SetTooltipText("The code comes from the real firmware TOTP manager running in the host simulator")
		if remaining == 0 && !p.detailLoading {
			p.loadSimulatorDetail()
		}
		return
	}
	p.progress.SetFraction(0)
	p.otp.SetLabel("— — —   — — —")
	p.otp.AddCSSClass("muted")
	if snapshot.Simulated && p.selected != nil && snapshot.State == uistate.Authenticated {
		p.timing.SetLabel("Loading code from firmware simulator…")
		p.timing.SetTooltipText("Simulation-only detail request in progress")
		return
	}
	if !snapshot.HasClock {
		p.timing.SetLabel("Time unavailable")
		p.timing.SetTooltipText(clockText(snapshot))
		return
	}
	p.timing.SetLabel("OTP timing unavailable via protocol v1")
	p.timing.SetTooltipText("The device clock is valid, but the entry period is not exposed")
}

func (p *authenticatorPage) loadSimulatorDetail() {
	if p.detailLoading || p.selected == nil || !p.snap.Simulated ||
		p.snap.State != uistate.Authenticated {
		return
	}
	p.detailLoading = true
	id := p.selected.ID
	p.controller.ReadSimulatorTOTP(id, func(detail vaultkey.SimulatorTOTPDetail, err error) {
		p.detailLoading = false
		if p.selected == nil || p.selected.ID != id || !p.snap.Simulated {
			return
		}
		if err != nil {
			p.updateDetailActions()
			showError(p.parent, "Could not read simulated authenticator", err)
			return
		}
		p.simDetail = &detail
		p.simFetched = time.Now()
		p.secretShown = false
		p.renderSelection()
		p.renderTiming(p.snap)
	})
}

func (p *authenticatorPage) clearSimulatorDetail() {
	if p.simDetail != nil {
		p.simDetail.Secret = ""
		p.simDetail.Code = ""
	}
	p.simDetail = nil
	p.simFetched = time.Time{}
	p.secretShown = false
	p.detailLoading = false
	if p.showSecret != nil {
		p.showSecret.SetLabel("Show secret")
	}
}

func (p *authenticatorPage) renderSecret() {
	if p.simDetail == nil {
		return
	}
	if p.secretShown {
		p.detail.set("secret", p.simDetail.Secret)
		p.showSecret.SetLabel("Hide secret")
	} else {
		p.detail.set("secret", "••••••••••••")
		p.showSecret.SetLabel("Show secret")
	}
}

func (p *authenticatorPage) updateDetailActions() {
	selected := p.snap.Simulated && p.snap.State == uistate.Authenticated &&
		!p.snap.Disconnecting && p.selected != nil
	available := selected && p.simDetail != nil
	p.refreshCode.SetSensitive(selected && !p.detailLoading)
	p.copyCode.SetSensitive(available)
	p.showSecret.SetSensitive(available)
	p.copySecret.SetSensitive(available)
	if p.snap.Simulated {
		p.notice.SetLabel("Simulation-only extension: the secret and code are temporary test values. The code is generated by the real firmware TOTP implementation.")
	} else {
		p.notice.SetLabel("Protocol v1 does not return TOTP secrets or generated codes. No code is calculated or fabricated by the companion.")
	}
}

func formatOTP(code string) string {
	switch len(code) {
	case 6:
		return code[:3] + " " + code[3:]
	case 8:
		return code[:4] + " " + code[4:]
	default:
		return code
	}
}

func (p *authenticatorPage) showAddDialog() {
	if p.snap.State != uistate.Authenticated || p.snap.Disconnecting {
		showInfo(p.parent, "Device authorization required", actionAuthorizationTooltip(p.snap.State))
		return
	}
	form := newFormDialog(
		p.parent,
		"Add authenticator",
		"Add",
		"Paste a complete otpauth:// URI. It is sent only to the authorized VaultKey session and is never retained by the companion.",
	)
	uri := form.entry("TOTP URI", "otpauth://totp/…", "", true)
	uri.GrabFocus()
	form.run(func() error {
		value := uri.Text()
		if err := vaultkey.ValidateTOTPURI(value); err != nil {
			return err
		}
		uri.SetText("")
		p.controller.AddTOTP(value, func(err error) {
			if err != nil {
				showError(p.parent, "Could not add authenticator", err)
				return
			}
			showInfo(p.parent, "Authenticator added", "The TOTP entry was stored on the VaultKey.")
		})
		return nil
	})
}

func (p *authenticatorPage) confirmDelete() {
	if p.selected == nil || p.snap.State != uistate.Authenticated || p.snap.Disconnecting {
		return
	}
	entry := *p.selected
	name := entry.Issuer
	if entry.Account != "" {
		name += " — " + entry.Account
	}
	confirm(
		p.parent,
		"Delete authenticator?",
		fmt.Sprintf("Delete “%s” from the VaultKey? This cannot be undone.", name),
		"Delete",
		true,
		func() {
			p.delete.SetSensitive(false)
			p.controller.Delete(vaultkey.TOTPEntry, entry.ID, func(err error) {
				if err != nil {
					showError(p.parent, "Could not delete authenticator", err)
					p.delete.SetSensitive(p.snap.State == uistate.Authenticated && !p.snap.Disconnecting)
				}
			})
		},
	)
}
