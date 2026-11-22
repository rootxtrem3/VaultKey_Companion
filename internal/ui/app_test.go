package ui

import (
	"os"
	"testing"

	"github.com/diamondburned/gotk4/pkg/gio/v2"
	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

func TestGTKApplicationSmoke(t *testing.T) {
	if os.Getenv("VAULTKEY_GTK_SMOKE") != "1" {
		t.Skip("set VAULTKEY_GTK_SMOKE=1 and provide a display")
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no graphical display is available")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	application := gtk.NewApplication(applicationID+".Smoke", gio.ApplicationFlagsNone)
	frontend := &frontend{
		application: application,
		build:       Build{Version: "test", Commit: "test", BuildDate: "test"},
		pages:       make(map[string]page),
	}
	application.ConnectActivate(func() {
		frontend.activate()
		glib.TimeoutAdd(200, func() {
			if frontend.window != nil {
				frontend.window.Close()
			} else {
				application.Quit()
			}
		})
	})

	if status := application.Run([]string{"vaultkey-ui-smoke"}); status != 0 {
		t.Fatalf("GTK application exited with status %d", status)
	}
}
