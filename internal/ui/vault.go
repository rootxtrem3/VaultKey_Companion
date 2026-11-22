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

type vaultPage struct {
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
	detail      *fieldGrid
	delete      *gtk.Button
	edit        *gtk.Button
	notice      *gtk.Label
	show        *gtk.Button
	copyUser    *gtk.Button
	copyPass    *gtk.Button

	rows          []vaultkey.CredentialSummary
	userLabels    map[uint32]*gtk.Label
	selected      *vaultkey.CredentialSummary
	revision      uint64
	snap          uistate.Snapshot
	searchTimer   glib.SourceHandle
	simDetail     *vaultkey.SimulatorCredentialDetail
	passwordShown bool
}

func newVaultPage(controller *uistate.Controller, parent *gtk.Window) *vaultPage {
	page := &vaultPage{
		controller: controller,
		parent:     parent,
	}
	root := gtk.NewBox(gtk.OrientationVertical, 0)
	root.AddCSSClass("page")
	page.root = root

	header, actions := pageHeader(
		"Vault",
		"Credential labels are read from the device; secret fields remain on the VaultKey.",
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
	page.search.SetPlaceholderText("Search services")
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
	serviceHeading := label("Service", "field-label")
	serviceHeading.SetHExpand(true)
	usernameHeading := label("Username", "field-label")
	usernameHeading.SetSizeRequest(150, -1)
	modifiedHeading := label("Modified", "field-label")
	modifiedHeading.SetSizeRequest(110, -1)
	columns.Attach(serviceHeading, 0, 0, 1, 1)
	columns.Attach(usernameHeading, 1, 0, 1, 1)
	columns.Attach(modifiedHeading, 2, 0, 1, 1)
	listPane.Append(columns)
	listPane.Append(separator())

	page.list = gtk.NewListBox()
	page.list.SetSelectionMode(gtk.SelectionSingle)
	page.list.SetActivateOnSingleClick(true)
	page.list.ConnectRowSelected(page.selectRow)

	page.empty = gtk.NewBox(gtk.OrientationVertical, 5)
	page.empty.SetHAlign(gtk.AlignCenter)
	page.empty.SetVAlign(gtk.AlignCenter)
	page.empty.SetVExpand(true)
	page.empty.Append(label("No credential labels", "empty-title"))
	page.empty.Append(label("Connect and authorize the device, or add a credential.", "empty-detail"))

	listStack := gtk.NewStack()
	page.stack = listStack
	listStack.SetVExpand(true)
	listStack.SetHhomogeneous(false)
	listStack.SetVhomogeneous(false)
	listStack.SetTransitionType(gtk.StackTransitionTypeNone)
	listScroller := gtk.NewScrolledWindow()
	listScroller.SetPolicy(gtk.PolicyAutomatic, gtk.PolicyAutomatic)
	listScroller.SetChild(page.list)
	listStack.AddNamed(listScroller, "list")
	listStack.AddNamed(page.empty, "empty")
	listStack.SetVisibleChildName("empty")
	listPane.Append(listStack)
	paned.SetStartChild(listPane)

	detailPane := page.buildDetailPane()
	paned.SetEndChild(detailPane)
	root.Append(paned)
	return page
}

func (p *vaultPage) buildDetailPane() *gtk.Box {
	pane := gtk.NewBox(gtk.OrientationVertical, 0)
	pane.AddCSSClass("detail-pane")
	pane.SetSizeRequest(250, -1)

	content := gtk.NewBox(gtk.OrientationVertical, 10)
	p.detailTitle = label("Select a credential", "page-title")
	p.detailTitle.SetWrap(true)
	content.Append(p.detailTitle)

	p.detail = newFieldGrid()
	p.detail.add("id", "Entry ID", "—")
	p.detail.add("service", "Service", "—")
	p.detail.add("username", "Username", "Not exposed by protocol v1")
	p.detail.add("modified", "Modified", "Not exposed by protocol v1")
	p.detail.add("password", "Password", "Not readable from the device")
	p.detail.add("url", "URL", "Not exposed by protocol v1")
	p.detail.add("notes", "Notes", "Not exposed by protocol v1")
	p.detail.add("created", "Created", "Not exposed by protocol v1")
	content.Append(p.detail.grid)

	p.notice = label(
		"VaultKey firmware protocol v1 returns only the entry ID and service label. Username, password, URL, notes, and modified time cannot be read back.",
		"page-subtitle",
	)
	p.notice.SetWrap(true)
	content.Append(p.notice)

	actions := gtk.NewGrid()
	actions.SetColumnSpacing(6)
	actions.SetRowSpacing(6)
	actions.SetColumnHomogeneous(true)
	p.show = gtk.NewButtonWithLabel("Show")
	p.copyUser = gtk.NewButtonWithLabel("Copy username")
	p.copyPass = gtk.NewButtonWithLabel("Copy password")
	typeUser := gtk.NewButtonWithLabel("Type username")
	typePassword := gtk.NewButtonWithLabel("Type password")
	for _, button := range []*gtk.Button{p.show, p.copyUser, p.copyPass} {
		button.SetSensitive(false)
		button.SetTooltipText("This value is not exposed by firmware protocol v1")
		button.SetHExpand(true)
	}
	p.show.ConnectClicked(func() {
		if p.simDetail == nil {
			return
		}
		p.passwordShown = !p.passwordShown
		p.renderPassword()
	})
	p.copyUser.ConnectClicked(func() {
		if p.simDetail != nil {
			copyText(p.simDetail.Username)
		}
	})
	p.copyPass.ConnectClicked(func() {
		if p.simDetail != nil {
			copyText(p.simDetail.Password)
		}
	})
	for _, button := range []*gtk.Button{typeUser, typePassword} {
		button.SetSensitive(false)
		button.SetTooltipText("HID typing is initiated from the VaultKey device UI")
		button.SetHExpand(true)
	}
	actions.Attach(p.show, 0, 0, 2, 1)
	actions.Attach(p.copyUser, 0, 1, 1, 1)
	actions.Attach(p.copyPass, 1, 1, 1, 1)
	actions.Attach(typeUser, 0, 2, 1, 1)
	actions.Attach(typePassword, 1, 2, 1, 1)
	content.Append(actions)

	content.Append(separator())
	mutations := gtk.NewGrid()
	mutations.SetColumnSpacing(6)
	mutations.SetColumnHomogeneous(true)
	p.edit = gtk.NewButtonWithLabel("Edit")
	p.edit.SetSensitive(false)
	p.edit.SetHExpand(true)
	p.edit.SetTooltipText("Safe editing requires readback fields not exposed by protocol v1")
	p.edit.ConnectClicked(p.showEditDialog)
	p.delete = gtk.NewButtonWithLabel("Delete")
	p.delete.AddCSSClass("danger")
	p.delete.SetHExpand(true)
	p.delete.ConnectClicked(p.confirmDelete)
	mutations.Attach(p.edit, 0, 0, 1, 1)
	mutations.Attach(p.delete, 1, 0, 1, 1)
	content.Append(mutations)

	scroller := gtk.NewScrolledWindow()
	scroller.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	scroller.SetVExpand(true)
	scroller.SetChild(content)
	pane.Append(scroller)
	return pane
}

func (p *vaultPage) Widget() gtk.Widgetter { return p.root }

func (p *vaultPage) FocusSearch() { p.search.GrabFocus() }

func (p *vaultPage) Update(snapshot uistate.Snapshot) {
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
	p.count.SetLabel(fmt.Sprintf("%d credentials", snapshot.CredentialTotal))
	p.updateStatus(snapshot)
	p.delete.SetSensitive(authorized && p.selected != nil)
	if !snapshot.State.DeviceOpen() && p.selected != nil {
		p.selected = nil
		p.renderSelection()
	}
	p.updateDetailActions()
}

func (p *vaultPage) updateStatus(snapshot uistate.Snapshot) {
	p.status.RemoveCSSClass("error-text")
	p.status.RemoveCSSClass("secondary")
	if snapshot.Listing {
		p.status.SetLabel("Loading credential labels…")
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

func (p *vaultPage) queueSearch() {
	if p.searchTimer != 0 {
		glib.SourceRemove(p.searchTimer)
	}
	p.searchTimer = glib.TimeoutAdd(250, func() {
		p.searchTimer = 0
		p.rebuild(p.filteredEntries())
	})
}

func (p *vaultPage) filteredEntries() []vaultkey.CredentialSummary {
	query := strings.ToLower(strings.TrimSpace(p.search.Text()))
	if query == "" {
		return p.snap.Credentials
	}
	result := make([]vaultkey.CredentialSummary, 0, len(p.snap.Credentials))
	for _, entry := range p.snap.Credentials {
		if strings.Contains(strings.ToLower(entry.Service), query) {
			result = append(result, entry)
		}
	}
	return result
}

func (p *vaultPage) rebuild(entries []vaultkey.CredentialSummary) {
	selectedID := uint32(0)
	if p.selected != nil {
		selectedID = p.selected.ID
	}
	p.selected = nil
	p.clearSimulatorDetail()
	p.rows = append(p.rows[:0], entries...)
	p.userLabels = make(map[uint32]*gtk.Label, len(entries))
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
		service := ellipsize(label(entry.Service, "field-value"))
		username := label("Unavailable", "field-muted")
		username.SetSizeRequest(150, -1)
		modified := label("Unavailable", "field-muted")
		modified.SetSizeRequest(110, -1)
		grid.Attach(service, 0, 0, 1, 1)
		grid.Attach(username, 1, 0, 1, 1)
		grid.Attach(modified, 2, 0, 1, 1)
		p.userLabels[entry.ID] = username
		row.SetChild(grid)
		p.list.Append(row)
		if entry.ID == selectedID {
			selectedRow = row
		}
	}

	if len(entries) == 0 {
		p.setListVisible(false)
		p.renderSelection()
		return
	}
	p.setListVisible(true)
	if selectedRow != nil {
		p.list.SelectRow(selectedRow)
	} else {
		p.renderSelection()
	}
}

func (p *vaultPage) setListVisible(hasEntries bool) {
	if hasEntries {
		p.stack.SetVisibleChildName("list")
	} else {
		p.stack.SetVisibleChildName("empty")
	}
}

func (p *vaultPage) selectRow(row *gtk.ListBoxRow) {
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

func (p *vaultPage) renderSelection() {
	if p.selected == nil {
		p.detailTitle.SetLabel("Select a credential")
		p.detail.set("id", "—")
		p.detail.set("service", "—")
		p.detail.set("username", "Not exposed by protocol v1")
		p.detail.set("modified", "Not exposed by protocol v1")
		p.detail.set("password", "Not readable from the device")
		p.detail.set("url", "Not exposed by protocol v1")
		p.detail.set("notes", "Not exposed by protocol v1")
		p.detail.set("created", "Not exposed by protocol v1")
		p.delete.SetSensitive(false)
		p.updateDetailActions()
		return
	}
	p.detailTitle.SetLabel(p.selected.Service)
	p.detail.set("id", fmt.Sprintf("%d", p.selected.ID))
	p.detail.set("service", p.selected.Service)
	p.detail.set("username", "Not exposed by protocol v1")
	p.detail.set("modified", "Not exposed by protocol v1")
	p.detail.set("password", "Not readable from the device")
	p.detail.set("url", "Not exposed by protocol v1")
	p.detail.set("notes", "Not exposed by protocol v1")
	p.detail.set("created", "Not exposed by protocol v1")
	if p.snap.Simulated && p.snap.State == uistate.Authenticated {
		if p.simDetail == nil {
			p.detail.set("username", "Loading simulated value…")
			p.detail.set("password", "Loading simulated value…")
			p.detail.set("url", "Loading simulated value…")
			p.detail.set("notes", "Loading simulated value…")
			p.detail.set("created", "Loading simulated value…")
		} else {
			p.detail.set("username", dash(p.simDetail.Username))
			p.detail.set("url", dash(p.simDetail.URL))
			p.detail.set("notes", dash(p.simDetail.Notes))
			p.detail.set("created", simulatorTime(p.simDetail.CreatedAt))
			p.renderPassword()
		}
	}
	p.delete.SetSensitive(p.snap.State == uistate.Authenticated && !p.snap.Disconnecting)
	p.updateDetailActions()
}

func (p *vaultPage) loadSimulatorDetail() {
	if p.selected == nil || !p.snap.Simulated || p.snap.State != uistate.Authenticated {
		return
	}
	id := p.selected.ID
	p.controller.ReadSimulatorCredential(id, func(detail vaultkey.SimulatorCredentialDetail, err error) {
		if p.selected == nil || p.selected.ID != id || !p.snap.Simulated {
			return
		}
		if err != nil {
			showError(p.parent, "Could not read simulated credential", err)
			return
		}
		p.simDetail = &detail
		if username := p.userLabels[id]; username != nil {
			username.SetLabel(dash(detail.Username))
			username.RemoveCSSClass("field-muted")
			username.AddCSSClass("field-value")
		}
		p.passwordShown = false
		p.renderSelection()
	})
}

func (p *vaultPage) clearSimulatorDetail() {
	if p.simDetail != nil {
		p.simDetail.Password = ""
		p.simDetail.Username = ""
		p.simDetail.URL = ""
		p.simDetail.Notes = ""
	}
	p.simDetail = nil
	p.passwordShown = false
	if p.show != nil {
		p.show.SetLabel("Show")
	}
}

func (p *vaultPage) renderPassword() {
	if p.simDetail == nil {
		return
	}
	if p.passwordShown {
		p.detail.set("password", p.simDetail.Password)
		p.show.SetLabel("Hide")
	} else {
		p.detail.set("password", "••••••••••••")
		p.show.SetLabel("Show")
	}
}

func (p *vaultPage) updateDetailActions() {
	available := p.snap.Simulated && p.snap.State == uistate.Authenticated &&
		!p.snap.Disconnecting && p.selected != nil && p.simDetail != nil
	for _, button := range []*gtk.Button{p.show, p.copyUser, p.copyPass} {
		button.SetSensitive(available)
		if available {
			button.SetTooltipText("Available only from the temporary simulator")
		} else {
			button.SetTooltipText("Physical firmware protocol v1 does not expose this value")
		}
	}
	p.edit.SetSensitive(available)
	if available {
		p.edit.SetTooltipText("Edit this temporary simulated credential")
	} else {
		p.edit.SetTooltipText("Safe editing requires readback fields not exposed by physical protocol v1")
	}
	if p.snap.Simulated {
		p.notice.SetLabel("Simulation-only extension: these are temporary test values from the host process. Physical VaultKeys never return them.")
	} else {
		p.notice.SetLabel("VaultKey firmware protocol v1 returns only the entry ID and service label. Username, password, URL, notes, and modified time cannot be read back.")
	}
}

func simulatorTime(unix int64) string {
	if unix <= 0 {
		return "Unavailable"
	}
	return time.Unix(unix, 0).UTC().Format("2006-01-02 15:04:05 UTC")
}

func (p *vaultPage) showAddDialog() {
	if p.snap.State != uistate.Authenticated || p.snap.Disconnecting {
		showInfo(p.parent, "Device authorization required", actionAuthorizationTooltip(p.snap.State))
		return
	}
	form := newFormDialog(
		p.parent,
		"Add credential",
		"Add",
		"The password is sent directly to the authorized VaultKey session and is never copied to the clipboard.",
	)
	service := form.entry("Service", "Required", "", false)
	username := form.entry("Username", "Optional", "", false)
	password := form.entry("Password", "Required", "", true)
	url := form.entry("URL", "Optional", "", false)
	notes := form.entry("Notes", "Optional", "", false)
	service.GrabFocus()

	form.run(func() error {
		input := vaultkey.CredentialInput{
			Service:  service.Text(),
			Username: username.Text(),
			Password: password.Text(),
			URL:      url.Text(),
			Notes:    notes.Text(),
		}
		if err := vaultkey.ValidateCredential(input); err != nil {
			return err
		}
		password.SetText("")
		p.controller.AddCredential(input, func(err error) {
			if err != nil {
				showError(p.parent, "Could not add credential", err)
				return
			}
			showInfo(p.parent, "Credential added", "The credential was stored on the VaultKey.")
		})
		return nil
	})
}

func (p *vaultPage) showEditDialog() {
	if p.selected == nil || p.simDetail == nil || !p.snap.Simulated ||
		p.snap.State != uistate.Authenticated || p.snap.Disconnecting {
		return
	}
	id := p.selected.ID
	detail := *p.simDetail
	form := newFormDialog(
		p.parent,
		"Edit simulated credential",
		"Save",
		"Simulation only. Saving sends a complete replacement through the real firmware update command.",
	)
	service := form.entry("Service", "Required", detail.Service, false)
	username := form.entry("Username", "Optional", detail.Username, false)
	password := form.entry("Password", "Required", detail.Password, true)
	url := form.entry("URL", "Optional", detail.URL, false)
	notes := form.entry("Notes", "Optional", detail.Notes, false)
	service.GrabFocus()

	form.run(func() error {
		input := vaultkey.CredentialInput{
			Service:  service.Text(),
			Username: username.Text(),
			Password: password.Text(),
			URL:      url.Text(),
			Notes:    notes.Text(),
		}
		if err := vaultkey.ValidateCredential(input); err != nil {
			return err
		}
		password.SetText("")
		p.controller.UpdateCredential(id, input, func(err error) {
			if err != nil {
				showError(p.parent, "Could not update simulated credential", err)
				return
			}
			p.clearSimulatorDetail()
			showInfo(p.parent, "Credential updated", "The temporary simulator credential was replaced.")
		})
		return nil
	})
}

func (p *vaultPage) confirmDelete() {
	if p.selected == nil || p.snap.State != uistate.Authenticated || p.snap.Disconnecting {
		return
	}
	entry := *p.selected
	confirm(
		p.parent,
		"Delete credential?",
		fmt.Sprintf("Delete “%s” from the VaultKey? This cannot be undone.", entry.Service),
		"Delete",
		true,
		func() {
			p.delete.SetSensitive(false)
			p.controller.Delete(vaultkey.CredentialEntry, entry.ID, func(err error) {
				if err != nil {
					showError(p.parent, "Could not delete credential", err)
					p.delete.SetSensitive(p.snap.State == uistate.Authenticated && !p.snap.Disconnecting)
				}
			})
		},
	)
}

func actionAuthorizationTooltip(state uistate.State) string {
	switch state {
	case uistate.Authenticated:
		return ""
	case uistate.Locked:
		return "Unlock the vault on the device, then authorize CDC for 5 minutes"
	case uistate.Connected:
		return "On the device, open USB Functions and authorize CDC for 5 minutes"
	default:
		return "Connect and authorize the VaultKey first"
	}
}
