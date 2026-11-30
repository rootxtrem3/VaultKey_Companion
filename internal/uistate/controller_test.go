package uistate

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rootxtrem3/VaultKey_Companion/pkg/vaultkey"
)

func TestDeriveState(t *testing.T) {
	tests := []struct {
		name   string
		status vaultkey.Status
		want   State
	}{
		{"connected", vaultkey.Status{}, Connected},
		{"authorized", vaultkey.Status{Provisioning: true}, Authenticated},
		{"locked wins", vaultkey.Status{Locked: true, Provisioning: true}, Locked},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := deriveState(test.status, nil); got != test.want {
				t.Fatalf("deriveState = %v, want %v", got, test.want)
			}
		})
	}
}

func TestApplyStatusClearsLabelsWhenAuthorizationExpires(t *testing.T) {
	snapshot := Snapshot{
		State:           Authenticated,
		Credentials:     []vaultkey.CredentialSummary{{ID: 1, Service: "example"}},
		TOTP:            []vaultkey.TOTPSummary{{ID: 2, Issuer: "example"}},
		CredentialTotal: 1,
		TOTPTotal:       1,
		Listing:         true,
	}
	applyStatus(&snapshot, vaultkey.Status{Provisioning: false})

	if snapshot.State != Connected {
		t.Fatalf("state = %v, want Connected", snapshot.State)
	}
	if len(snapshot.Credentials) != 0 || len(snapshot.TOTP) != 0 {
		t.Fatalf("entry labels were retained: %#v", snapshot)
	}
	if snapshot.CredentialTotal != 0 || snapshot.TOTPTotal != 0 || snapshot.Listing {
		t.Fatalf("list metadata was retained: %#v", snapshot)
	}
	if snapshot.ListRevision != 1 {
		t.Fatalf("list revision = %d, want 1", snapshot.ListRevision)
	}
}

func TestSelectPortOnlyWhenIdle(t *testing.T) {
	var got Snapshot
	controller := New(Options{})
	controller.SetListener(func(snapshot Snapshot) { got = snapshot })
	controller.snap.Ports = []string{"/dev/ttyACM0", "/dev/ttyACM1"}
	controller.snap.State = USBDetected

	controller.SelectPort("/dev/ttyACM1")
	if got.Port != "/dev/ttyACM1" || got.State != USBDetected {
		t.Fatalf("port selection = %q state %v", got.Port, got.State)
	}

	controller.snap.State = Authenticated
	controller.SelectPort("/dev/ttyACM0")
	if got.Port != "/dev/ttyACM1" {
		t.Fatalf("port changed during an open session: %q", got.Port)
	}

	controller.snap.State = USBDetected
	controller.SelectPort("/dev/ttyACM9")
	if got.Port != "/dev/ttyACM1" {
		t.Fatalf("unknown port was accepted: %q", got.Port)
	}
}

func TestExplicitSimulatorPortIsMarkedAndDescribed(t *testing.T) {
	port := filepath.Join(t.TempDir(), "tty")
	if err := os.WriteFile(port, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var got Snapshot
	controller := New(Options{SimulatorPort: port})
	controller.SetListener(func(snapshot Snapshot) { got = snapshot })
	controller.Scan()
	if !contains(got.Ports, port) {
		t.Fatalf("simulator port missing from candidates: %#v", got.Ports)
	}
	if len(got.Ports) == 0 || got.Ports[0] != port {
		t.Fatalf("explicit simulator was not selected first: %#v", got.Ports)
	}
	controller.SelectPort(port)
	if !got.Simulated || got.Port != port {
		t.Fatalf("simulator selection was not marked: %#v", got)
	}
	if !got.USB.Found || got.USB.Product != "SIMULATED VaultKey rev-D" {
		t.Fatalf("simulator descriptor = %#v", got.USB)
	}
}

func TestSimulatorDetailsRequireExplicitSimulatedSession(t *testing.T) {
	controller := New(Options{Post: func(fn func()) { fn() }})
	denied := make(chan error, 1)
	controller.ReadSimulatorCredential(7, func(_ vaultkey.SimulatorCredentialDetail, err error) {
		denied <- err
	})
	if err := <-denied; err == nil {
		t.Fatal("physical/disconnected snapshot was allowed simulator access")
	}

	device := &blockingDevice{}
	controller.device = device
	controller.snap.State = Authenticated
	controller.snap.Simulated = true
	credentials := make(chan vaultkey.SimulatorCredentialDetail, 1)
	controller.ReadSimulatorCredential(7, func(detail vaultkey.SimulatorCredentialDetail, err error) {
		if err != nil {
			t.Errorf("credential detail: %v", err)
		}
		credentials <- detail
	})
	select {
	case detail := <-credentials:
		if detail.ID != 7 || detail.Password != "temporary-password" {
			t.Fatalf("credential detail = %#v", detail)
		}
	case <-time.After(time.Second):
		t.Fatal("simulator credential callback timed out")
	}

	totp := make(chan vaultkey.SimulatorTOTPDetail, 1)
	controller.ReadSimulatorTOTP(8, func(detail vaultkey.SimulatorTOTPDetail, err error) {
		if err != nil {
			t.Errorf("TOTP detail: %v", err)
		}
		totp <- detail
	})
	select {
	case detail := <-totp:
		if detail.ID != 8 || detail.Code != "123456" {
			t.Fatalf("TOTP detail = %#v", detail)
		}
	case <-time.After(time.Second):
		t.Fatal("simulator TOTP callback timed out")
	}
}

func TestReadCredentialRequiresAuthenticatedPhysicalSession(t *testing.T) {
	controller := New(Options{Post: func(fn func()) { fn() }})
	denied := make(chan error, 1)
	controller.ReadCredential(7, func(_ vaultkey.CredentialDetail, err error) {
		denied <- err
	})
	if err := <-denied; err == nil {
		t.Fatal("disconnected snapshot was allowed to read a credential")
	}

	controller.device = &blockingDevice{}
	controller.snap = Snapshot{State: Authenticated, Simulated: false}
	read := make(chan vaultkey.CredentialDetail, 1)
	controller.ReadCredential(7, func(detail vaultkey.CredentialDetail, err error) {
		if err != nil {
			t.Errorf("credential detail: %v", err)
		}
		read <- detail
	})
	select {
	case detail := <-read:
		if detail.ID != 7 || detail.Password != "test-password" {
			t.Fatalf("credential detail = %#v", detail)
		}
	case <-time.After(time.Second):
		t.Fatal("credential read callback timed out")
	}
}

func TestDisconnectReturnsBeforeInFlightReadAndScrubs(t *testing.T) {
	device := &blockingDevice{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	controller := New(Options{Post: func(fn func()) { fn() }})
	controller.device = device
	controller.snap = Snapshot{
		State:       Authenticated,
		HasHello:    true,
		HasStatus:   true,
		HasClock:    true,
		Credentials: []vaultkey.CredentialSummary{{ID: 7, Service: "example"}},
		TOTP:        []vaultkey.TOTPSummary{{ID: 8, Issuer: "example"}},
	}

	final := make(chan Snapshot, 4)
	controller.SetListener(func(snapshot Snapshot) { final <- snapshot })
	go func() { _, _ = controller.readStatus() }()
	select {
	case <-device.started:
	case <-time.After(time.Second):
		t.Fatal("status read did not start")
	}

	started := time.Now()
	controller.Disconnect()
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("Disconnect blocked for %v", elapsed)
	}

	close(device.release)
	deadline := time.After(2 * time.Second)
	for {
		select {
		case snapshot := <-final:
			if snapshot.Disconnecting {
				continue
			}
			if snapshot.State != Disconnected && snapshot.State != USBDetected {
				continue
			}
			if snapshot.HasHello || snapshot.HasStatus || snapshot.HasClock {
				t.Fatalf("device state was not scrubbed: %#v", snapshot)
			}
			if len(snapshot.Credentials) != 0 || len(snapshot.TOTP) != 0 {
				t.Fatalf("entry labels were not scrubbed: %#v", snapshot)
			}
			if !device.closedValue() {
				t.Fatal("device was not closed")
			}
			return
		case <-deadline:
			t.Fatal("disconnect did not finish")
		}
	}
}

type blockingDevice struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	mu      sync.Mutex
	closed  bool
}

func (d *blockingDevice) PortName() string      { return "/dev/test" }
func (d *blockingDevice) Hello() vaultkey.Hello { return vaultkey.Hello{Product: "VaultKey"} }
func (d *blockingDevice) Close() error {
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
	return nil
}
func (d *blockingDevice) Status(context.Context) (vaultkey.Status, error) {
	d.once.Do(func() { close(d.started) })
	<-d.release
	return vaultkey.Status{Provisioning: true}, nil
}
func (d *blockingDevice) Time(context.Context) (vaultkey.Clock, error) {
	return vaultkey.Clock{}, nil
}
func (d *blockingDevice) SetTime(context.Context, int64) (vaultkey.Clock, error) {
	return vaultkey.Clock{}, nil
}
func (d *blockingDevice) List(context.Context, string, uint32, uint32) (vaultkey.ServiceList, error) {
	return vaultkey.ServiceList{}, nil
}
func (d *blockingDevice) ListAll(context.Context, string, time.Duration) (vaultkey.ServiceList, error) {
	return vaultkey.ServiceList{}, nil
}
func (d *blockingDevice) GetCredential(_ context.Context, id uint32) (vaultkey.CredentialDetail, error) {
	return vaultkey.CredentialDetail{ID: id, Password: "test-password"}, nil
}
func (d *blockingDevice) AddCredential(context.Context, vaultkey.CredentialInput) (uint32, error) {
	return 0, nil
}
func (d *blockingDevice) UpdateCredential(context.Context, uint32, vaultkey.CredentialInput) (uint32, error) {
	return 0, nil
}
func (d *blockingDevice) AddTOTP(context.Context, string) (uint32, error) { return 0, nil }
func (d *blockingDevice) Delete(context.Context, vaultkey.EntryType, uint32) error {
	return nil
}
func (d *blockingDevice) Lock(context.Context) error { return nil }
func (d *blockingDevice) Doctor(context.Context) (vaultkey.DoctorReport, error) {
	return vaultkey.DoctorReport{}, nil
}
func (d *blockingDevice) SimulatorCredential(
	_ context.Context,
	id uint32,
) (vaultkey.SimulatorCredentialDetail, error) {
	return vaultkey.SimulatorCredentialDetail{ID: id, Password: "temporary-password"}, nil
}
func (d *blockingDevice) SimulatorTOTP(
	_ context.Context,
	id uint32,
) (vaultkey.SimulatorTOTPDetail, error) {
	return vaultkey.SimulatorTOTPDetail{ID: id, Code: "123456"}, nil
}

func (d *blockingDevice) closedValue() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}
