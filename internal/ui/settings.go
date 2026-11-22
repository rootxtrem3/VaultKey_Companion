package ui

import (
	"fmt"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/rootxtrem3/VaultKey_Companion/internal/config"
	"github.com/rootxtrem3/VaultKey_Companion/internal/uistate"
)

type settingsPage struct {
	root       *gtk.Box
	controller *uistate.Controller
	parent     *gtk.Window
	settings   config.Settings

	firmware *fieldGrid
	sync     *gtk.Button
	snap     uistate.Snapshot
}

func newSettingsPage(
	controller *uistate.Controller,
	parent *gtk.Window,
	settings config.Settings,
) *settingsPage {
	page := &settingsPage{
		controller: controller,
		parent:     parent,
		settings:   settings,
	}
	root := gtk.NewBox(gtk.OrientationVertical, 0)
	root.AddCSSClass("page")
	page.root = root

	header, _ := pageHeader(
		"Settings",
		"Device operations and local companion preferences.",
	)
	root.Append(header)
	root.Append(separator())

	scroller := gtk.NewScrolledWindow()
	scroller.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	scroller.SetVExpand(true)
	content := gtk.NewBox(gtk.OrientationVertical, 0)
	content.SetMarginStart(24)
	content.SetMarginEnd(24)
	content.SetMarginTop(8)
	content.SetMarginBottom(28)

	content.Append(sectionTitle("DEVICE"))
	device := gtk.NewGrid()
	device.SetColumnSpacing(24)
	device.SetRowSpacing(12)
	device.SetHExpand(true)

	lockTimeout := gtk.NewSpinButtonWithRange(30, 3600, 30)
	lockTimeout.SetValue(float64(settings.LockTimeoutSeconds))
	lockTimeout.SetSensitive(false)
	lockTimeout.SetTooltipText("Firmware protocol v1 does not expose the device lock timeout")
	addSettingRow(
		device, 0, "Lock timeout",
		"Read-only until the firmware exposes this setting over VKCP.",
		lockTimeout,
	)

	page.sync = gtk.NewButtonWithLabel("Synchronize now")
	page.sync.ConnectClicked(func() {
		confirm(
			page.parent,
			"Synchronize device clock?",
			"This writes the host's current UTC time to the VaultKey RTC.",
			"Synchronize",
			false,
			func() {
				page.sync.SetSensitive(false)
				controller.SynchronizeClock(func(err error) {
					page.sync.SetSensitive(page.snap.State == uistate.Authenticated && !page.snap.Disconnecting)
					if err != nil {
						showError(page.parent, "Clock synchronization failed", err)
						return
					}
					showInfo(page.parent, "Clock synchronized", "The VaultKey RTC was set to the current UTC time.")
				})
			},
		)
	})
	addSettingRow(
		device, 1, "Synchronize clock",
		"Write the host UTC time only after explicit confirmation.",
		page.sync,
	)
	content.Append(device)

	content.Append(sectionTitle("SECURITY"))
	security := gtk.NewGrid()
	security.SetColumnSpacing(24)
	security.SetRowSpacing(12)
	security.SetHExpand(true)

	requireConfirmation := gtk.NewSwitch()
	requireConfirmation.SetActive(true)
	requireConfirmation.SetSensitive(false)
	requireConfirmation.SetTooltipText("Sensitive actions always require explicit confirmation")
	addSettingRow(
		security, 0, "Require physical confirmation",
		"Device authorization and explicit confirmation are required for sensitive actions.",
		requireConfirmation,
	)

	clearSession := gtk.NewSwitch()
	clearSession.SetActive(true)
	clearSession.SetSensitive(false)
	clearSession.SetTooltipText("Sensitive session state is always cleared on disconnect")
	addSettingRow(
		security, 1, "Clear session when disconnected",
		"Required security behavior; this cannot be disabled.",
		clearSession,
	)
	content.Append(security)

	content.Append(sectionTitle("FIRMWARE"))
	page.firmware = newFieldGrid()
	page.firmware.add("version", "Version", "Unavailable")
	page.firmware.add("hardware", "Hardware revision", "Unavailable")
	page.firmware.add("protocol", "Protocol", "Unavailable")
	content.Append(page.firmware.grid)

	checkUpdate := gtk.NewButtonWithLabel("Check for update")
	checkUpdate.SetHAlign(gtk.AlignStart)
	checkUpdate.ConnectClicked(func() {
		showInfo(
			page.parent,
			"Update check unavailable",
			"No signed firmware update service is configured in this build. The installed version shown above comes directly from the connected device.",
		)
	})
	content.Append(checkUpdate)

	content.Append(sectionTitle("APPLICATION"))
	application := gtk.NewGrid()
	application.SetColumnSpacing(24)
	application.SetRowSpacing(12)
	application.SetHExpand(true)

	startMinimized := gtk.NewSwitch()
	startMinimized.SetActive(settings.StartMinimized)
	startMinimized.ConnectStateSet(func(state bool) bool {
		page.settings.StartMinimized = state
		page.save()
		return false
	})
	addSettingRow(
		application, 0, "Start minimized",
		"Keep the first window hidden until the application is activated again.",
		startMinimized,
	)

	closeToTray := gtk.NewSwitch()
	closeToTray.SetActive(false)
	closeToTray.SetSensitive(false)
	closeToTray.SetTooltipText("A desktop status notifier is not available in this build")
	addSettingRow(
		application, 1, "Close to tray",
		"Unavailable until a native StatusNotifier integration is installed.",
		closeToTray,
	)
	content.Append(application)

	scroller.SetChild(content)
	root.Append(scroller)
	return page
}

func (p *settingsPage) Widget() gtk.Widgetter { return p.root }

func (p *settingsPage) Update(snapshot uistate.Snapshot) {
	p.snap = snapshot
	if snapshot.HasHello {
		p.firmware.set("version", dash(snapshot.Hello.Firmware))
		p.firmware.set("hardware", dash(snapshot.Hello.Hardware))
		p.firmware.set("protocol", fmt.Sprintf("VKCP %d", snapshot.Hello.Protocol))
	} else {
		p.firmware.set("version", "Unavailable")
		p.firmware.set("hardware", "Unavailable")
		p.firmware.set("protocol", "Unavailable")
	}
	p.sync.SetSensitive(snapshot.State == uistate.Authenticated && !snapshot.Disconnecting)
	p.sync.SetTooltipText(syncTooltip(snapshot.State))
}

func (p *settingsPage) save() {
	if err := config.Save(p.settings); err != nil {
		showError(p.parent, "Could not save application settings", err)
	}
}

func addSettingRow(grid *gtk.Grid, row int, title, detail string, control gtk.Widgetter) {
	text := gtk.NewBox(gtk.OrientationVertical, 2)
	text.SetHExpand(true)
	text.Append(label(title, "field-value"))
	detailLabel := label(detail, "page-subtitle")
	detailLabel.SetWrap(true)
	text.Append(detailLabel)
	grid.Attach(text, 0, row, 1, 1)

	holder := gtk.NewBox(gtk.OrientationHorizontal, 0)
	holder.SetHAlign(gtk.AlignEnd)
	holder.SetVAlign(gtk.AlignCenter)
	holder.Append(control)
	grid.Attach(holder, 1, row, 1, 1)
}

func syncTooltip(state uistate.State) string {
	switch state {
	case uistate.Authenticated:
		return "Synchronize the VaultKey RTC with host UTC time"
	case uistate.Locked:
		return "Unlock the vault and authorize CDC on the device first"
	default:
		return "Connect and authorize the device first"
	}
}
