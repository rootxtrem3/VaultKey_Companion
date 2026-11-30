package ui

import (
	"fmt"

	"github.com/diamondburned/gotk4/pkg/gtk/v4"
	"github.com/rootxtrem3/VaultKey_Companion/internal/uistate"
)

type overviewPage struct {
	root       *gtk.Box
	controller *uistate.Controller
	parent     *gtk.Window

	device       *fieldGrid
	usb          *fieldGrid
	storage      *fieldGrid
	session      *fieldGrid
	stateTitle   *gtk.Label
	stateCopy    *gtk.Label
	vaultValue   *gtk.Label
	storageValue *gtk.Label
	entriesValue *gtk.Label
	deviceValue  *gtk.Label
	deviceCopy   *gtk.Label
	nextStep     *gtk.Label

	errorBox     *gtk.Box
	errorMessage *gtk.Label
	errorHint    *gtk.Label

	connect *gtk.Button
	lock    *gtk.Button
	snap    uistate.Snapshot
}

func newOverviewPage(controller *uistate.Controller, parent *gtk.Window) *overviewPage {
	page := &overviewPage{controller: controller, parent: parent}
	root := gtk.NewBox(gtk.OrientationVertical, 0)
	root.AddCSSClass("page")
	page.root = root

	header, actions := pageHeader("Your VaultKey", "Your device and vault, at a glance.")
	refresh := gtk.NewButtonFromIconName("view-refresh-symbolic")
	refresh.SetTooltipText("Refresh device state (Ctrl+R)")
	refresh.ConnectClicked(controller.Refresh)
	actions.Append(refresh)

	page.lock = gtk.NewButtonWithLabel("Lock vault")
	page.lock.SetTooltipText("Lock the vault on the device")
	page.lock.ConnectClicked(func() {
		confirm(
			page.parent,
			"Lock the VaultKey?",
			"This locks the vault immediately and revokes the active CDC authorization.",
			"Lock",
			false,
			controller.Lock,
		)
	})

	page.connect = gtk.NewButtonWithLabel("Connect device")
	page.connect.AddCSSClass("primary")
	page.connect.ConnectClicked(func() {
		if page.snap.State.DeviceOpen() {
			controller.Disconnect()
			return
		}
		controller.Connect(page.snap.Port)
	})
	root.Append(header)
	root.Append(separator())

	scroller := gtk.NewScrolledWindow()
	scroller.SetPolicy(gtk.PolicyNever, gtk.PolicyAutomatic)
	scroller.SetVExpand(true)
	content := gtk.NewBox(gtk.OrientationVertical, 0)
	content.SetMarginStart(24)
	content.SetMarginEnd(24)
	content.SetMarginTop(8)
	content.SetMarginBottom(24)

	page.errorBox = gtk.NewBox(gtk.OrientationVertical, 3)
	page.errorBox.AddCSSClass("inline-error")
	page.errorBox.SetMarginTop(8)
	page.errorMessage = label("", "error-text")
	page.errorMessage.SetWrap(true)
	page.errorHint = label("", "page-subtitle")
	page.errorHint.SetWrap(true)
	errorDetails := gtk.NewButtonWithLabel("Details")
	errorDetails.SetHAlign(gtk.AlignStart)
	errorDetails.ConnectClicked(func() {
		if page.snap.Error != nil {
			showErrorInfo(page.parent, "VaultKey connection error", *page.snap.Error)
		}
	})
	page.errorBox.Append(page.errorMessage)
	page.errorBox.Append(page.errorHint)
	page.errorBox.Append(errorDetails)
	page.errorBox.SetVisible(false)
	content.Append(page.errorBox)

	// A single, friendly summary replaces the old wall of protocol fields.
	hero := gtk.NewBox(gtk.OrientationHorizontal, 16)
	hero.AddCSSClass("overview-hero")
	hero.SetMarginTop(10)
	hero.SetMarginBottom(18)
	hero.SetHExpand(true)
	statusIcon := iconImage("security-high-symbolic", "changes-prevent-symbolic")
	statusIcon.SetPixelSize(30)
	statusIcon.AddCSSClass("overview-hero-icon")
	hero.Append(statusIcon)
	heroText := gtk.NewBox(gtk.OrientationVertical, 4)
	heroText.SetHExpand(true)
	page.stateTitle = label("Connect your VaultKey", "overview-hero-title")
	page.stateCopy = label("Plug in your device to see your vault status.", "overview-hero-copy")
	page.stateCopy.SetWrap(true)
	heroText.Append(page.stateTitle)
	heroText.Append(page.stateCopy)
	hero.Append(heroText)
	page.connect.SetVAlign(gtk.AlignCenter)
	hero.Append(page.connect)
	page.lock.SetVAlign(gtk.AlignCenter)
	hero.Append(page.lock)
	content.Append(hero)

	stats := gtk.NewGrid()
	stats.AddCSSClass("overview-stats")
	stats.SetColumnSpacing(12)
	stats.SetColumnHomogeneous(true)
	page.vaultValue = label("Not connected", "overview-stat-value")
	page.storageValue = label("Unavailable", "overview-stat-value")
	page.entriesValue = label("—", "overview-stat-value")
	for i, item := range []struct {
		title string
		value *gtk.Label
	}{
		{"VAULT", page.vaultValue},
		{"STORAGE", page.storageValue},
		{"SAVED ITEMS", page.entriesValue},
	} {
		card := gtk.NewBox(gtk.OrientationVertical, 7)
		card.AddCSSClass("overview-card")
		card.Append(label(item.title, "overview-stat-label"))
		card.Append(item.value)
		stats.Attach(card, i, 0, 1, 1)
	}
	content.Append(stats)

	page.deviceValue = label("VaultKey", "overview-device-title")
	page.deviceCopy = label("Connect a device to see its firmware details.", "overview-device-copy")
	page.deviceCopy.SetWrap(true)
	deviceCard := gtk.NewBox(gtk.OrientationVertical, 5)
	deviceCard.AddCSSClass("overview-device")
	deviceCard.SetMarginTop(14)
	deviceCard.Append(label("DEVICE", "overview-stat-label"))
	deviceCard.Append(page.deviceValue)
	deviceCard.Append(page.deviceCopy)
	content.Append(deviceCard)

	nextCard := gtk.NewBox(gtk.OrientationVertical, 5)
	nextCard.AddCSSClass("overview-next")
	nextCard.SetMarginTop(14)
	nextCard.Append(label("NEXT STEP", "overview-stat-label"))
	page.nextStep = label("Connect your device to get started.", "overview-next-copy")
	page.nextStep.SetWrap(true)
	nextCard.Append(page.nextStep)
	content.Append(nextCard)

	page.device = newFieldGrid()
	page.device.add("product", "Device", "Unavailable")
	page.device.add("firmware", "Firmware", "Unavailable")
	page.device.add("hardware", "Hardware revision", "Unavailable")
	page.device.add("protocol", "Protocol", "Unavailable")
	page.usb = newFieldGrid()
	page.usb.add("port", "Port", "Not detected")
	page.usb.add("device", "USB device", "Unavailable")
	page.usb.add("driver", "USB driver", "Unavailable")
	page.usb.add("interfaces", "Interfaces", "Unavailable")
	page.storage = newFieldGrid()
	page.storage.add("state", "Storage", "Unavailable")
	page.storage.add("credentials", "Credentials", "Unavailable")
	page.storage.add("totp", "Authenticator entries", "Unavailable")
	page.session = newFieldGrid()
	page.session.add("state", "Connection", "Disconnected")
	page.session.add("vault", "Vault", "Unavailable")
	page.session.add("authorization", "CDC authorization", "Unavailable")
	page.session.add("clock", "Device clock", "Unavailable")
	technical := gtk.NewBox(gtk.OrientationVertical, 4)
	technical.Append(sectionTitle("DEVICE"))
	technical.Append(page.device.grid)
	technical.Append(sectionTitle("USB"))
	technical.Append(page.usb.grid)
	technical.Append(sectionTitle("STORAGE"))
	technical.Append(page.storage.grid)
	technical.Append(sectionTitle("SESSION"))
	technical.Append(page.session.grid)
	expander := gtk.NewExpander("Technical details")
	expander.AddCSSClass("overview-details")
	expander.SetMarginTop(22)
	expander.SetChild(technical)
	content.Append(expander)

	scroller.SetChild(content)
	root.Append(scroller)
	return page
}

func (p *overviewPage) Widget() gtk.Widgetter { return p.root }

func (p *overviewPage) Update(snapshot uistate.Snapshot) {
	p.snap = snapshot

	switch snapshot.State {
	case uistate.USBDetected:
		p.stateTitle.SetLabel("VaultKey is ready to connect")
		p.stateCopy.SetLabel("Your device is plugged in. Connect to check its status.")
		p.nextStep.SetLabel("Connect to VaultKey to view storage and session status.")
	case uistate.Connecting:
		p.stateTitle.SetLabel("Connecting to your device")
		p.stateCopy.SetLabel("This usually takes a few seconds.")
		p.nextStep.SetLabel("Keep VaultKey plugged in while the connection starts.")
	case uistate.Connected, uistate.Locked:
		p.stateTitle.SetLabel("VaultKey is connected")
		p.stateCopy.SetLabel("Unlock the vault on the device to continue.")
		p.nextStep.SetLabel("Unlock on VaultKey, then authorize the companion from USB Functions.")
	case uistate.Authenticated:
		p.stateTitle.SetLabel("Your vault is ready")
		p.stateCopy.SetLabel("VaultKey is connected and authorized for this session.")
		p.nextStep.SetLabel("Open Vault or Authenticator from the sidebar to manage saved items.")
	case uistate.Error:
		p.stateTitle.SetLabel("Connection needs attention")
		p.stateCopy.SetLabel("Check the connection details below, then try again.")
		p.nextStep.SetLabel("Reconnect your device or review the connection error for a suggested fix.")
	default:
		p.stateTitle.SetLabel("Connect your VaultKey")
		p.stateCopy.SetLabel("Plug in your device to see your vault status.")
		p.nextStep.SetLabel("Connect your device to get started.")
	}

	message, hint := shortError(snapshot.Error)
	p.errorMessage.SetLabel(message)
	p.errorHint.SetLabel(hint)
	p.errorHint.SetVisible(hint != "")
	p.errorBox.SetVisible(message != "")

	if snapshot.HasHello {
		p.device.set("product", dash(snapshot.Hello.Product))
		p.device.set("firmware", dash(snapshot.Hello.Firmware))
		p.device.set("hardware", dash(snapshot.Hello.Hardware))
		p.device.set("protocol", fmt.Sprintf("VKCP %d", snapshot.Hello.Protocol))
		p.deviceValue.SetLabel(dash(snapshot.Hello.Product))
		p.deviceCopy.SetLabel(fmt.Sprintf("Firmware %s · Hardware %s", dash(snapshot.Hello.Firmware), dash(snapshot.Hello.Hardware)))
	} else {
		p.device.set("product", "Unavailable")
		p.device.set("firmware", "Unavailable")
		p.device.set("hardware", "Unavailable")
		p.device.set("protocol", "Unavailable")
		p.deviceValue.SetLabel("VaultKey")
		p.deviceCopy.SetLabel("Connect a device to see its firmware details.")
	}

	p.usb.set("port", dash(snapshot.Port))
	p.usb.set("device", describeUSB(snapshot.USB))
	if snapshot.HasStatus {
		p.usb.set("driver", enabledText(snapshot.Status.USBDriver))
		p.usb.set("interfaces", interfaceSummary(snapshot.Status.CDC, snapshot.Status.HID))
	} else {
		p.usb.set("driver", "Unavailable")
		p.usb.set("interfaces", dash(snapshot.USB.Interface))
	}

	if snapshot.HasStatus {
		p.storage.set("state", dash(snapshot.Status.Storage))
		p.storage.set("credentials", optionalCount(snapshot.Status.Credentials))
		p.storage.set("totp", optionalCount(snapshot.Status.TOTP))
		if snapshot.Status.Storage == "ready" {
			p.storage.setClass("state", "success")
		} else {
			p.storage.setClass("state", "warning")
		}
		if snapshot.Status.Storage == "ready" {
			p.storageValue.SetLabel("Ready")
			p.storageValue.SetCSSClasses([]string{"overview-stat-value", "success"})
		} else {
			p.storageValue.SetLabel(dash(snapshot.Status.Storage))
			p.storageValue.SetCSSClasses([]string{"overview-stat-value", "warning"})
		}
		if snapshot.Status.Locked {
			p.vaultValue.SetLabel("Locked")
			p.vaultValue.SetCSSClasses([]string{"overview-stat-value", "warning"})
		} else {
			p.vaultValue.SetLabel("Unlocked")
			p.vaultValue.SetCSSClasses([]string{"overview-stat-value", "success"})
		}
		p.entriesValue.SetLabel(savedItems(snapshot.Status.Credentials, snapshot.Status.TOTP))
	} else {
		p.storage.set("state", "Unavailable")
		p.storage.set("credentials", "Unavailable")
		p.storage.set("totp", "Unavailable")
		p.storage.setClass("state", "field-muted")
		p.storageValue.SetLabel("Unavailable")
		p.storageValue.SetCSSClasses([]string{"overview-stat-value", "muted"})
		p.vaultValue.SetLabel("Not connected")
		p.vaultValue.SetCSSClasses([]string{"overview-stat-value", "muted"})
		p.entriesValue.SetLabel("—")
	}

	p.session.set("state", snapshot.State.String())
	p.session.setClass("state", stateClass(snapshot.State))
	if snapshot.HasStatus {
		if snapshot.Status.Locked {
			p.session.set("vault", "Locked")
			p.session.setClass("vault", "error-text")
		} else {
			p.session.set("vault", "Unlocked")
			p.session.setClass("vault", "success")
		}
		if snapshot.Status.Provisioning {
			p.session.set("authorization", "Authorized")
			p.session.setClass("authorization", "success")
		} else {
			p.session.set("authorization", "Not authorized")
			p.session.setClass("authorization", "warning")
		}
	} else {
		p.session.set("vault", "Unavailable")
		p.session.set("authorization", "Unavailable")
		p.session.setClass("vault", "field-muted")
		p.session.setClass("authorization", "field-muted")
	}
	p.session.set("clock", clockText(snapshot))
	if snapshot.HasClock {
		p.session.setClass("clock", "")
	} else if snapshot.ClockErr != "" {
		p.session.setClass("clock", "warning")
	} else {
		p.session.setClass("clock", "field-muted")
	}

	p.updateActions(snapshot)
}

func (p *overviewPage) updateActions(snapshot uistate.Snapshot) {
	if snapshot.Disconnecting {
		p.lock.SetVisible(false)
		p.connect.SetLabel("Disconnecting…")
		p.connect.SetSensitive(false)
		p.connect.SetVisible(true)
		return
	}
	p.lock.SetVisible(snapshot.State.DeviceOpen() && snapshot.State != uistate.Locked)
	p.lock.SetSensitive(snapshot.State == uistate.Authenticated)

	switch snapshot.State {
	case uistate.Connecting:
		p.connect.SetLabel("Connecting…")
		p.connect.SetSensitive(false)
		p.connect.SetVisible(true)
	case uistate.Connected, uistate.Authenticated, uistate.Locked:
		p.connect.SetLabel("Disconnect")
		p.connect.SetSensitive(true)
		p.connect.SetVisible(true)
	case uistate.USBDetected:
		p.connect.SetLabel("Connect")
		p.connect.SetSensitive(true)
		p.connect.SetVisible(true)
	case uistate.Error:
		p.connect.SetLabel("Reconnect")
		p.connect.SetSensitive(snapshot.Port != "")
		p.connect.SetVisible(snapshot.Port != "")
	default:
		p.connect.SetVisible(false)
	}
}

func optionalCount(value *uint64) string {
	if value == nil {
		return "Unavailable until authorized"
	}
	return fmt.Sprintf("%d", *value)
}

func savedItems(credentials, totp *uint64) string {
	if credentials == nil || totp == nil {
		return "Authorize to view"
	}
	return fmt.Sprintf("%d credentials · %d codes", *credentials, *totp)
}

func enabledText(value bool) string {
	if value {
		return "Active"
	}
	return "Inactive"
}

func interfaceSummary(cdc, hid bool) string {
	result := ""
	if cdc {
		result = "CDC"
	}
	if hid {
		if result != "" {
			result += ", "
		}
		result += "HID"
	}
	if result == "" {
		return "None active"
	}
	return result
}
