// Package ui implements the native GTK4 desktop interface.
package ui

import (
	"os"
	"strings"
	"sync"
	"time"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/rootxtrem3/VaultKey_Companion/internal/config"
	"github.com/rootxtrem3/VaultKey_Companion/internal/uistate"
)

const applicationID = "io.github.rootxtrem3.VaultKeyCompanion"

// Build identifies this executable in the device diagnostics.
type Build struct {
	Version   string
	Commit    string
	BuildDate string
}

// Run starts the GTK application and returns its process exit status.
func Run(arguments []string, build Build) int {
	id := applicationID
	if strings.TrimSpace(os.Getenv("VAULTKEY_SIMULATOR_PORT")) != "" {
		// Keep an explicit simulator launch independent from a normal running
		// instance, which must never acquire simulator state by activation.
		id += ".Simulator"
	}
	application := gtk.NewApplication(id, gio.ApplicationFlagsNone)
	frontend := &frontend{
		application: application,
		build:       build,
		pages:       make(map[string]page),
	}
	application.ConnectActivate(frontend.activate)
	return application.Run(arguments)
}

type page interface {
	Widget() gtk.Widgetter
	Update(uistate.Snapshot)
}

type searchablePage interface {
	FocusSearch()
}

type activatablePage interface{ Activate() }

type frontend struct {
	application *gtk.Application
	build       Build

	window               *gtk.ApplicationWindow
	stack                *gtk.Stack
	navigation           *gtk.ListBox
	paned                *gtk.Paned
	sidebar              *gtk.Box
	brandMark            *gtk.Label
	navLabels            []*gtk.Label
	brandCopy            *gtk.Box
	deviceCopy           *gtk.Box
	sidebarStatus        *gtk.Label
	collapseButton       *gtk.Button
	sidebarCollapsed     bool
	expandedSidebarWidth int
	pages                map[string]page

	statusIcon  *gtk.Image
	statusLabel *gtk.Label
	simBanner   *gtk.Box

	controller   *uistate.Controller
	settings     config.Settings
	lastState    uistate.State
	lastSnapshot uistate.Snapshot

	closeOnce sync.Once
}

func (f *frontend) activate() {
	if f.window != nil {
		f.window.Present()
		return
	}

	settings, settingsErr := config.Load()
	f.settings = settings
	simulatorPort := strings.TrimSpace(os.Getenv("VAULTKEY_SIMULATOR_PORT"))

	provider := gtk.NewCSSProvider()
	provider.LoadFromData(material3GTKCSS())
	if display := defaultDisplay(); display != nil {
		gtk.StyleContextAddProviderForDisplay(display, provider, gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
	}

	window := gtk.NewApplicationWindow(f.application)
	f.window = window
	window.SetTitle("VaultKey Companion")
	window.SetDefaultSize(1280, 820)
	window.SetSizeRequest(480, 600)

	f.controller = uistate.New(uistate.Options{
		Post:             func(fn func()) { glib.IdleAdd(fn) },
		Version:          f.build.Version,
		Commit:           f.build.Commit,
		BuildDate:        f.build.BuildDate,
		SimulatorPort:    simulatorPort,
		Timeout:          6 * time.Second,
		DiscoveryTimeout: 15 * time.Second,
	})

	window.SetTitlebar(f.buildHeader())
	window.SetChild(f.buildMainLayout())
	f.installActions()
	f.controller.SetListener(f.update)
	window.ConnectCloseRequest(func() bool {
		f.closeOnce.Do(func() {
			window.SetSensitive(false)
			go func() {
				f.controller.Close()
				glib.IdleAdd(func() {
					window.Destroy()
					f.application.Quit()
				})
			}()
		})
		return true
	})

	if settingsErr != nil || !settings.StartMinimized || simulatorPort != "" {
		window.Present()
	}
	if settingsErr != nil {
		showError(&window.Window, "Could not load application settings", settingsErr)
	}
	f.controller.Start()
}

func (f *frontend) buildHeader() *gtk.HeaderBar {
	header := gtk.NewHeaderBar()
	header.SetShowTitleButtons(true)

	title := gtk.NewBox(gtk.OrientationVertical, 0)
	title.Append(label("VaultKey Companion", "product-name"))
	title.Append(label("Device security utility", "product-sub"))
	header.SetTitleWidget(title)

	statusButton := gtk.NewButton()
	statusButton.SetHasFrame(false)
	statusButton.SetTooltipText("Open USB connection details")
	status := gtk.NewBox(gtk.OrientationHorizontal, 7)
	f.statusIcon = iconImage("network-wired-symbolic", "network-wired-symbolic")
	f.statusIcon.AddCSSClass("status-icon-disconnected")
	f.statusLabel = label("Disconnected", "status-label")
	status.Append(f.statusIcon)
	status.Append(f.statusLabel)
	statusButton.SetChild(status)
	statusButton.ConnectClicked(func() { f.showPage("usb") })
	header.PackEnd(statusButton)

	return header
}

func (f *frontend) buildMainLayout() *gtk.Box {
	root := gtk.NewBox(gtk.OrientationHorizontal, 0)
	paned := gtk.NewPaned(gtk.OrientationHorizontal)
	f.paned = paned
	paned.SetWideHandle(true)
	paned.SetPosition(252)
	paned.SetResizeStartChild(false)
	paned.SetResizeEndChild(true)
	paned.SetShrinkStartChild(false)
	paned.SetShrinkEndChild(false)
	f.expandedSidebarWidth = 252
	sidebar := gtk.NewBox(gtk.OrientationVertical, 12)
	f.sidebar = sidebar
	sidebar.AddCSSClass("reference-sidebar")
	// Keep the pane's minimum width smaller than its initial divider position
	// so the user can resize the drawer by dragging the divider.
	sidebar.SetSizeRequest(180, -1)

	brand := gtk.NewBox(gtk.OrientationHorizontal, 9)
	brand.AddCSSClass("sidebar-brand")
	f.brandMark = label("VK", "brand-mark")
	f.brandMark.SetHAlign(gtk.AlignCenter)
	brand.Append(f.brandMark)
	f.brandCopy = gtk.NewBox(gtk.OrientationVertical, 1)
	f.brandCopy.Append(label("VaultKey", "brand-title"))
	f.brandCopy.Append(label("HARDWARE COMPANION", "brand-subtitle"))
	f.brandCopy.SetHExpand(true)
	brand.Append(f.brandCopy)
	f.collapseButton = gtk.NewButtonFromIconName("go-previous-symbolic")
	f.collapseButton.SetHasFrame(false)
	f.collapseButton.SetTooltipText("Collapse navigation")
	f.collapseButton.ConnectClicked(f.toggleSidebar)
	brand.Append(f.collapseButton)
	sidebar.Append(brand)

	deviceCard := gtk.NewBox(gtk.OrientationHorizontal, 9)
	deviceCard.AddCSSClass("sidebar-device-card")
	deviceCard.Append(iconImage("drive-removable-media-symbolic", "network-wired-symbolic"))
	f.deviceCopy = gtk.NewBox(gtk.OrientationVertical, 2)
	f.deviceCopy.Append(label("Device status", "sidebar-device-title"))
	f.sidebarStatus = label("Not connected", "sidebar-device-status")
	f.deviceCopy.Append(f.sidebarStatus)
	deviceCard.Append(f.deviceCopy)
	sidebar.Append(deviceCard)

	navigation := gtk.NewListBox()
	f.navigation = navigation
	navigation.AddCSSClass("nav-rail")
	navigation.SetSelectionMode(gtk.SelectionSingle)
	navigation.SetActivateOnSingleClick(true)
	navigation.SetVExpand(true)

	items := []struct {
		name     string
		caption  string
		icon     string
		fallback string
	}{
		{"overview", "Overview", "view-grid-symbolic", "preferences-system-symbolic"},
		{"vault", "Entries", "dialog-password-symbolic", "security-high-symbolic"},
		{"add", "Add credential", "list-add-symbolic", "document-new-symbolic"},
		{"authenticator", "TOTP", "security-high-symbolic", "dialog-password-symbolic"},
		{"activity", "Activity", "utilities-system-monitor-symbolic", "view-list-symbolic"},
		{"usb", "USB diagnostics", "drive-removable-media-symbolic", "network-wired-symbolic"},
		{"settings", "Settings", "preferences-system-symbolic", "view-grid-symbolic"},
	}

	for _, item := range items {
		row := gtk.NewListBoxRow()
		row.SetName(item.name)
		row.AddCSSClass("nav-row")
		box := gtk.NewBox(gtk.OrientationHorizontal, 10)
		box.AddCSSClass("nav-item")
		image := iconImage(item.icon, item.fallback)
		image.AddCSSClass("nav-icon")
		box.Append(image)
		caption := label(item.caption, "nav-label")
		box.Append(caption)
		f.navLabels = append(f.navLabels, caption)
		row.SetTooltipText(item.caption)
		row.SetChild(box)
		navigation.Append(row)
	}

	stack := gtk.NewStack()
	f.stack = stack
	stack.SetHExpand(true)
	stack.SetVExpand(true)
	stack.SetHhomogeneous(false)
	stack.SetVhomogeneous(false)
	stack.SetTransitionType(gtk.StackTransitionTypeNone)

	content := gtk.NewBox(gtk.OrientationVertical, 0)
	content.SetHExpand(true)
	content.SetVExpand(true)
	f.simBanner = gtk.NewBox(gtk.OrientationHorizontal, 8)
	f.simBanner.AddCSSClass("simulation-banner")
	f.simBanner.SetVisible(false)
	warning := iconImage("dialog-warning-symbolic", "dialog-information-symbolic")
	warning.AddCSSClass("warning")
	f.simBanner.Append(warning)
	simText := label(
		"SIMULATED DEVICE — firmware-backed host process; data is temporary and no hardware security is present.",
		"simulation-text",
	)
	simText.SetWrap(true)
	f.simBanner.Append(simText)
	content.Append(f.simBanner)
	content.Append(stack)

	f.pages["overview"] = newOverviewPage(f.controller, &f.window.Window)
	f.pages["vault"] = newVaultPage(f.controller, &f.window.Window)
	f.pages["authenticator"] = newAuthenticatorPage(f.controller, &f.window.Window)
	f.pages["usb"] = newUSBPage(f.controller)
	f.pages["settings"] = newSettingsPage(f.controller, &f.window.Window, f.settings)
	f.pages["activity"] = newActivityPage(f.controller)
	for _, item := range items {
		// The Add credential row is an action that opens the vault's add
		// dialog; it is not a page registered in the stack.
		if pg, ok := f.pages[item.name]; ok {
			stack.AddNamed(pg.Widget(), item.name)
		}
	}

	navigation.ConnectRowSelected(func(row *gtk.ListBoxRow) {
		if row != nil {
			name := row.Name()
			if name == "add" {
				stack.SetVisibleChildName("vault")
				if target, ok := f.pages["vault"].(activatablePage); ok {
					target.Activate()
				}
				return
			}
			stack.SetVisibleChildName(name)
		}
	})
	navigation.SelectRow(navigation.RowAtIndex(0))

	sidebar.Append(navigation)
	paned.SetStartChild(sidebar)
	paned.SetEndChild(content)
	root.Append(paned)
	return root
}

func (f *frontend) toggleSidebar() {
	f.sidebarCollapsed = !f.sidebarCollapsed
	if f.sidebarCollapsed {
		if width := f.paned.Position(); width > 100 {
			f.expandedSidebarWidth = width
		}
		f.sidebar.AddCSSClass("collapsed")
		f.sidebar.SetSizeRequest(72, -1)
		f.paned.SetPosition(72)
		f.brandMark.SetVisible(false)
		f.brandCopy.SetVisible(false)
		f.deviceCopy.SetVisible(false)
		f.collapseButton.SetIconName("go-next-symbolic")
		f.collapseButton.SetTooltipText("Expand navigation")
	} else {
		f.sidebar.RemoveCSSClass("collapsed")
		f.sidebar.SetSizeRequest(180, -1)
		f.paned.SetPosition(f.expandedSidebarWidth)
		f.brandMark.SetVisible(true)
		f.brandCopy.SetVisible(true)
		f.deviceCopy.SetVisible(true)
		f.collapseButton.SetIconName("go-previous-symbolic")
		f.collapseButton.SetTooltipText("Collapse navigation")
	}
	for _, caption := range f.navLabels {
		caption.SetVisible(!f.sidebarCollapsed)
	}
}

func (f *frontend) installActions() {
	refresh := gio.NewSimpleAction("refresh", nil)
	refresh.ConnectActivate(func(*glib.Variant) { f.controller.Refresh() })
	f.application.AddAction(refresh)
	f.application.SetAccelsForAction("app.refresh", []string{"<Control>r", "F5"})

	search := gio.NewSimpleAction("search", nil)
	search.ConnectActivate(func(*glib.Variant) {
		if f.stack == nil {
			return
		}
		name := f.visiblePageName()
		if page, ok := f.pages[name].(searchablePage); ok {
			page.FocusSearch()
		}
	})
	f.application.AddAction(search)
	f.application.SetAccelsForAction("app.search", []string{"<Control>f"})

	quit := gio.NewSimpleAction("quit", nil)
	quit.ConnectActivate(func(*glib.Variant) {
		if f.window != nil {
			f.window.Close()
		}
	})
	f.application.AddAction(quit)
	f.application.SetAccelsForAction("app.quit", []string{"<Control>q"})
}

func (f *frontend) update(snapshot uistate.Snapshot) {
	if f.window == nil {
		return
	}
	f.lastSnapshot = snapshot

	name, fallback := statusIconName(snapshot.State)
	if display := defaultDisplay(); display != nil {
		theme := gtk.IconThemeGetForDisplay(display)
		if theme != nil && !theme.HasIcon(name) {
			name = fallback
		}
	}
	f.statusIcon.SetFromIconName(name)
	for _, class := range []string{
		"status-icon-disconnected", "status-icon-active",
		"status-icon-warning", "status-icon-error",
	} {
		f.statusIcon.RemoveCSSClass(class)
	}
	if snapshot.Disconnecting || (snapshot.Simulated && snapshot.State != uistate.Error) {
		f.statusIcon.AddCSSClass("status-icon-warning")
	} else {
		f.statusIcon.AddCSSClass(iconClass(snapshot.State))
	}
	if snapshot.Disconnecting {
		f.statusLabel.SetLabel("Disconnecting")
		f.sidebarStatus.SetLabel("Disconnecting")
	} else if snapshot.Simulated {
		f.statusLabel.SetLabel("SIMULATED · " + snapshot.State.String())
		f.sidebarStatus.SetLabel("SIMULATED · " + snapshot.State.String())
	} else {
		f.statusLabel.SetLabel(snapshot.State.String())
		f.sidebarStatus.SetLabel(snapshot.State.String())
	}
	f.simBanner.SetVisible(snapshot.Simulated)
	if snapshot.State == uistate.Authenticated && f.lastState != uistate.Authenticated {
		f.controller.RefreshList("")
	}
	f.lastState = snapshot.State

	for _, page := range f.pages {
		page.Update(snapshot)
	}
}

func (f *frontend) showPage(name string) {
	if f.stack == nil || f.navigation == nil {
		return
	}
	for index, candidate := range []string{"overview", "vault", "add", "authenticator", "activity", "usb", "settings"} {
		if candidate != name {
			continue
		}
		row := f.navigation.RowAtIndex(index)
		already := f.navigation.SelectedRow() == row
		f.navigation.SelectRow(row)
		if name == "add" {
			// The Add credential row is an action, not a stack child. Selecting
			// it runs the row handler, which opens the vault page and its add
			// dialog. Re-selecting an already active row emits no signal.
			if already {
				f.stack.SetVisibleChildName("vault")
				if target, ok := f.pages["vault"].(activatablePage); ok {
					target.Activate()
				}
			}
			return
		}
		f.stack.SetVisibleChildName(name)
		return
	}
}

func (f *frontend) visiblePageName() string {
	row := f.navigation.SelectedRow()
	if row == nil {
		return ""
	}
	name := row.Name()
	if name == "add" {
		// The add action always lands on the vault page.
		return "vault"
	}
	return name
}
