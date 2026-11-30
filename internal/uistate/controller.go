// Package uistate owns the desktop session state machine and all device
// access. It has no GTK dependency: results are marshalled to the UI thread by
// the caller through Options.Post.
package uistate

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rootxtrem3/VaultKey_Companion/internal/apperr"
	"github.com/rootxtrem3/VaultKey_Companion/internal/transport"
	"github.com/rootxtrem3/VaultKey_Companion/internal/usbdev"
	"github.com/rootxtrem3/VaultKey_Companion/pkg/session"
	"github.com/rootxtrem3/VaultKey_Companion/pkg/vaultkey"
)

var errNoDevice = errors.New("uistate: no device connection")

type simulatorReader interface {
	SimulatorCredential(context.Context, uint32) (vaultkey.SimulatorCredentialDetail, error)
	SimulatorTOTP(context.Context, uint32) (vaultkey.SimulatorTOTPDetail, error)
}

// Options configures a Controller.
type Options struct {
	// Post runs fn on the UI thread. The GTK entry point supplies
	// glib.IdleAdd; tests can run it inline.
	Post func(fn func())

	Version   string
	Commit    string
	BuildDate string

	// SimulatorPort is an explicit development-only PTY. It is never inferred
	// or enabled automatically and remains visibly marked in every snapshot.
	SimulatorPort string

	Timeout          time.Duration
	DiscoveryTimeout time.Duration
}

// Controller serializes device access and publishes immutable snapshots.
type Controller struct {
	opts Options

	mu       sync.Mutex
	snap     Snapshot
	listener func(Snapshot)
	closed   bool
	started  bool
	closing  bool
	epoch    uint64
	listSeq  uint64
	watch    context.CancelFunc
	session  context.Context
	cancel   context.CancelFunc

	// opMu guards device and is held for every device call, so serial I/O
	// never interleaves between connect, watch, and user actions.
	opMu   sync.Mutex
	device session.Device
}

// New creates a controller in the disconnected state.
func New(opts Options) *Controller {
	opts.SimulatorPort = strings.TrimSpace(opts.SimulatorPort)
	if opts.Post == nil {
		opts.Post = func(fn func()) { fn() }
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 6 * time.Second
	}
	if opts.DiscoveryTimeout <= 0 {
		opts.DiscoveryTimeout = 15 * time.Second
	}
	return &Controller{opts: opts, snap: Snapshot{State: Disconnected}}
}

// SetListener installs the snapshot receiver. It is normally called once
// before Start, on the UI thread.
func (c *Controller) SetListener(listener func(Snapshot)) {
	c.mu.Lock()
	c.listener = listener
	snapshot := c.snap.clone()
	c.mu.Unlock()
	if listener != nil {
		c.opts.Post(func() { listener(snapshot) })
	}
}

// Start performs a non-invasive USB scan. It does not open or reset the port.
func (c *Controller) Start() {
	c.mu.Lock()
	if c.started || c.closed {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()
	c.Scan()
}

// Scan refreshes the list of candidate USB serial ports through sysfs.
func (c *Controller) Scan() {
	ports, err := transport.Candidates()
	if c.opts.SimulatorPort != "" {
		if _, statErr := os.Stat(c.opts.SimulatorPort); statErr == nil &&
			!contains(ports, c.opts.SimulatorPort) {
			// Explicit simulator mode selects the simulator first even when a
			// physical serial device is also attached.
			ports = append([]string{c.opts.SimulatorPort}, ports...)
		}
	}
	c.update(func(s *Snapshot) {
		s.Ports = ports
		switch s.State {
		case Disconnected, USBDetected, Error:
			if len(ports) > 0 {
				if !contains(ports, s.Port) {
					s.Port = ports[0]
				}
				s.State = USBDetected
				s.Simulated = c.isSimulatorPort(s.Port)
				s.USB = c.describePort(s.Port)
			} else {
				s.State = Disconnected
				s.Port = ""
				s.Simulated = false
				s.USB = usbdev.Info{}
			}
		default:
			if s.Port != "" {
				s.Simulated = c.isSimulatorPort(s.Port)
				s.USB = c.describePort(s.Port)
			}
		}
		if err != nil {
			info := apperr.Classify(err)
			s.Error = &info
		}
	})
}

// SelectPort changes the inactive USB candidate shown by the UI. It never
// opens the serial port and is ignored while a session is active.
func (c *Controller) SelectPort(port string) {
	c.mu.Lock()
	allowed := !c.closed && !c.closing && !c.snap.State.DeviceOpen() &&
		c.snap.State != Connecting && contains(c.snap.Ports, port)
	c.mu.Unlock()
	if !allowed {
		return
	}
	c.update(func(s *Snapshot) {
		s.Port = port
		s.Simulated = c.isSimulatorPort(port)
		s.USB = c.describePort(port)
		s.State = USBDetected
		s.Error = nil
	})
}

// Connect opens the selected port and reads identity and status. It never
// retries automatically.
func (c *Controller) Connect(port string) {
	c.mu.Lock()
	if c.closed || c.closing || c.snap.State == Connecting || c.snap.State.DeviceOpen() {
		c.mu.Unlock()
		return
	}
	if port == "" {
		port = c.snap.Port
	}
	if port == "" && len(c.snap.Ports) > 0 {
		port = c.snap.Ports[0]
	}
	if port == "" {
		c.mu.Unlock()
		c.setLocalError("no VaultKey port is available")
		return
	}
	c.epoch++
	epoch := c.epoch
	c.mu.Unlock()

	c.stopWatch()
	c.update(func(s *Snapshot) {
		s.State = Connecting
		s.Port = port
		s.Simulated = c.isSimulatorPort(port)
		s.Error = nil
		s.USB = c.describePort(port)
		s.Hello = vaultkey.Hello{}
		s.HasHello = false
		s.Status = vaultkey.Status{}
		s.HasStatus = false
		s.Clock = vaultkey.Clock{}
		s.HasClock = false
		s.ClockErr = ""
		s.Credentials = nil
		s.TOTP = nil
		s.CredentialTotal = 0
		s.TOTPTotal = 0
	})

	go c.open(epoch, port)
}

func (c *Controller) open(epoch uint64, port string) {
	ctx, cancel := context.WithTimeout(context.Background(), c.opts.DiscoveryTimeout)
	defer cancel()
	device, err := vaultkey.Open(ctx, vaultkey.OpenOptions{
		Port:         port,
		ProbeTimeout: 3 * time.Second,
		Version:      c.opts.Version,
		Commit:       c.opts.Commit,
		BuildDate:    c.opts.BuildDate,
	})
	if err != nil {
		c.connectFailed(epoch, port, err)
		return
	}

	c.opMu.Lock()
	c.mu.Lock()
	if c.closed || c.epoch != epoch {
		c.mu.Unlock()
		c.opMu.Unlock()
		_ = device.Close()
		return
	}
	sessionCtx, sessionCancel := context.WithCancel(context.Background())
	c.session = sessionCtx
	c.cancel = sessionCancel
	c.mu.Unlock()
	c.device = device
	c.opMu.Unlock()

	hello := device.Hello()
	c.updateIf(epoch, func(s *Snapshot) {
		if s.State != Connecting {
			return
		}
		s.Hello = hello
		s.HasHello = true
		s.State = Connected
	})

	status, statusErr := c.readStatus()
	if statusErr != nil && isConnectionLoss(statusErr) {
		c.disconnectWithError(epoch, statusErr)
		return
	}
	c.updateIf(epoch, func(s *Snapshot) {
		if s.State != Connecting && s.State != Connected {
			return
		}
		if statusErr == nil {
			applyStatus(s, status)
		} else {
			info := apperr.Classify(statusErr)
			s.Error = &info
		}
	})

	c.readClock(epoch)
	c.startWatch(epoch)
}

func (c *Controller) connectFailed(epoch uint64, port string, err error) {
	info := apperr.Classify(err)
	c.updateIf(epoch, func(s *Snapshot) {
		s.State = Error
		s.Port = port
		s.Simulated = c.isSimulatorPort(port)
		s.USB = c.describePort(port)
		s.Error = &info
	})
}

// Disconnect closes the device explicitly. It returns immediately so a slow
// serial operation can never block the GTK main loop. Closing the port drops
// DTR and revokes the firmware's temporary CDC authorization.
func (c *Controller) Disconnect() {
	c.mu.Lock()
	if c.closed || c.closing {
		c.mu.Unlock()
		return
	}
	c.closing = true
	c.epoch++
	cancel := c.cancel
	c.cancel = nil
	c.session = nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	c.stopWatch()
	c.update(func(s *Snapshot) {
		s.Disconnecting = true
	})

	go func() {
		c.opMu.Lock()
		device := c.device
		c.device = nil
		if device != nil {
			_ = device.Close()
		}
		c.opMu.Unlock()

		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return
		}
		c.closing = false
		c.mu.Unlock()
		c.update(func(s *Snapshot) {
			s.State = Disconnected
			s.Disconnecting = false
			s.Hello = vaultkey.Hello{}
			s.HasHello = false
			s.Status = vaultkey.Status{}
			s.HasStatus = false
			s.Clock = vaultkey.Clock{}
			s.HasClock = false
			s.ClockErr = ""
			s.Credentials = nil
			s.TOTP = nil
			s.CredentialTotal = 0
			s.TOTPTotal = 0
			s.ListRevision++
			s.Listing = false
			s.Error = nil
		})
		c.Scan()
	}()
}

// Refresh scans USB state and, when open, refreshes status and clock.
func (c *Controller) Refresh() {
	c.Scan()
	c.mu.Lock()
	epoch := c.epoch
	open := c.snap.State.DeviceOpen()
	c.mu.Unlock()
	if !open {
		return
	}
	go func() {
		status, err := c.readStatus()
		if err != nil {
			if isConnectionLoss(err) {
				c.disconnectWithError(epoch, err)
				return
			}
			c.updateIf(epoch, func(s *Snapshot) {
				info := apperr.Classify(err)
				s.Error = &info
			})
			return
		}
		c.updateIf(epoch, func(s *Snapshot) {
			applyStatus(s, status)
			s.Error = nil
		})
		c.readClock(epoch)
	}()
}

// RefreshList loads every page of credential and TOTP labels matching query.
func (c *Controller) RefreshList(query string) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.listSeq++
	seq := c.listSeq
	epoch := c.epoch
	open := c.snap.State.DeviceOpen()
	c.mu.Unlock()

	if !open {
		c.update(func(s *Snapshot) {
			s.Credentials = nil
			s.TOTP = nil
			s.CredentialTotal = 0
			s.TOTPTotal = 0
			s.ListRevision++
		})
		return
	}

	c.update(func(s *Snapshot) { s.Listing = true })
	go func() {
		ctx, cancel := c.operationContext(30 * time.Second)
		defer cancel()
		result, err := c.readList(ctx, query)

		c.mu.Lock()
		current := !c.closed && c.epoch == epoch && c.listSeq == seq
		c.mu.Unlock()
		if !current {
			return
		}

		c.update(func(s *Snapshot) {
			s.Listing = false
			if err != nil {
				info := apperr.Classify(err)
				s.Error = &info
				return
			}
			s.Credentials = result.Credentials
			s.TOTP = result.TOTP
			s.CredentialTotal = result.CredentialTotal
			s.TOTPTotal = result.TOTPTotal
			s.ListRevision++
			s.Error = nil
		})
	}()
}

// Lock requests LOCK_DEVICE.
func (c *Controller) Lock() {
	c.mu.Lock()
	epoch := c.epoch
	c.mu.Unlock()
	go func() {
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			return device.Lock(ctx)
		})
		c.recordActivity("lock", err)
		if err != nil {
			c.updateIf(epoch, func(s *Snapshot) {
				info := apperr.Classify(err)
				s.Error = &info
			})
			return
		}
		c.updateIf(epoch, func(s *Snapshot) {
			s.State = Locked
			s.Status.Locked = true
			clearEntryLabels(s)
		})
	}()
}

// AddCredential stores a complete credential. The firmware has no partial
// update, so every field is sent.
func (c *Controller) AddCredential(input vaultkey.CredentialInput, done func(error)) {
	c.mu.Lock()
	epoch := c.epoch
	c.mu.Unlock()
	go func() {
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			_, err := device.AddCredential(ctx, input)
			return err
		})
		c.recordActivity("credentials.add", err)
		c.finishIf(epoch, done, err)
		if err == nil {
			c.refreshAfterMutationIf(epoch)
		}
	}()
}

// UpdateCredential replaces every field of an existing credential. The GTK
// UI enables this only when explicit simulator readback supplied all fields;
// physical protocol-v1 entries cannot be edited safely from partial data.
func (c *Controller) UpdateCredential(
	id uint32,
	input vaultkey.CredentialInput,
	done func(error),
) {
	c.mu.Lock()
	epoch := c.epoch
	c.mu.Unlock()
	go func() {
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			_, err := device.UpdateCredential(ctx, id, input)
			return err
		})
		c.recordActivity("credentials.update", err)
		c.finishIf(epoch, done, err)
		if err == nil {
			c.refreshAfterMutationIf(epoch)
		}
	}()
}

// AddTOTP stores a TOTP URI.
func (c *Controller) AddTOTP(uri string, done func(error)) {
	c.mu.Lock()
	epoch := c.epoch
	c.mu.Unlock()
	go func() {
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			_, err := device.AddTOTP(ctx, uri)
			return err
		})
		c.recordActivity("totp.add", err)
		c.finishIf(epoch, done, err)
		if err == nil {
			c.refreshAfterMutationIf(epoch)
		}
	}()
}

// ReadCredential retrieves full fields only while the device session is
// physically unlocked and CDC provisioning is authorized. Callers must clear
// returned fields after use.
func (c *Controller) ReadCredential(id uint32, done func(vaultkey.CredentialDetail, error)) {
	c.mu.Lock()
	epoch := c.epoch
	allowed := !c.closed && !c.closing && c.snap.State == Authenticated
	simulated := c.snap.Simulated
	c.mu.Unlock()
	if !allowed || id == 0 {
		c.postCredentialDetail(epoch, done, vaultkey.CredentialDetail{},
			&vaultkey.RequestError{Message: "physical unlock and CDC authorization are required"})
		return
	}
	go func() {
		var detail vaultkey.CredentialDetail
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			if simulated {
				reader, ok := device.(simulatorReader)
				if !ok {
					return &vaultkey.RequestError{Message: "simulator credential access is unavailable"}
				}
				simDetail, err := reader.SimulatorCredential(ctx, id)
				if err != nil {
					return err
				}
				detail = simDetail
				return nil
			}
			var err error
			detail, err = device.GetCredential(ctx, id)
			return err
		})
		c.recordActivity("credentials.get", err)
		c.mu.Lock()
		current := !c.closed && !c.closing && c.epoch == epoch && c.snap.State == Authenticated
		c.mu.Unlock()
		if current {
			c.opts.Post(func() {
				if done != nil {
					done(detail, err)
				}
			})
		} else {
			clearCredentialDetail(&detail)
		}
	}()
}

func (c *Controller) postCredentialDetail(epoch uint64, done func(vaultkey.CredentialDetail, error), detail vaultkey.CredentialDetail, err error) {
	if done == nil {
		return
	}
	c.mu.Lock()
	current := !c.closed && !c.closing && c.epoch == epoch
	c.mu.Unlock()
	if current {
		c.opts.Post(func() { done(detail, err) })
	}
}

// clearCredentialDetail overwrites secret-bearing Go strings before dropping
// an obsolete result. Go strings are immutable, so this only clears fields by
// replacement and limits their lifetime; it is not guaranteed zeroization.
func clearCredentialDetail(detail *vaultkey.CredentialDetail) {
	detail.Username = ""
	detail.Password = ""
	detail.URL = ""
	detail.Notes = ""
}

// ReadSimulatorCredential retrieves temporary test data from the explicit host
// simulator. It is unavailable for every physical-device snapshot.
func (c *Controller) ReadSimulatorCredential(
	id uint32,
	done func(vaultkey.SimulatorCredentialDetail, error),
) {
	epoch, allowed := c.simulatorRequestAllowed()
	if !allowed {
		c.postSimulatorCredential(done, vaultkey.SimulatorCredentialDetail{},
			&vaultkey.RequestError{Message: "simulator credential access is unavailable"})
		return
	}
	go func() {
		var detail vaultkey.SimulatorCredentialDetail
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			reader, ok := device.(simulatorReader)
			if !ok {
				return &vaultkey.RequestError{Message: "connected device has no simulator extension"}
			}
			var err error
			detail, err = reader.SimulatorCredential(ctx, id)
			return err
		})
		if c.currentSimulator(epoch) {
			c.postSimulatorCredential(done, detail, err)
		}
	}()
}

// ReadSimulatorTOTP retrieves temporary test TOTP material and a code generated
// by the real firmware TOTP manager in the host simulator.
func (c *Controller) ReadSimulatorTOTP(
	id uint32,
	done func(vaultkey.SimulatorTOTPDetail, error),
) {
	epoch, allowed := c.simulatorRequestAllowed()
	if !allowed {
		c.postSimulatorTOTP(done, vaultkey.SimulatorTOTPDetail{},
			&vaultkey.RequestError{Message: "simulator authenticator access is unavailable"})
		return
	}
	go func() {
		var detail vaultkey.SimulatorTOTPDetail
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			reader, ok := device.(simulatorReader)
			if !ok {
				return &vaultkey.RequestError{Message: "connected device has no simulator extension"}
			}
			var err error
			detail, err = reader.SimulatorTOTP(ctx, id)
			return err
		})
		if c.currentSimulator(epoch) {
			c.postSimulatorTOTP(done, detail, err)
		}
	}()
}

// Delete removes one credential or TOTP entry.
func (c *Controller) Delete(entryType vaultkey.EntryType, id uint32, done func(error)) {
	c.mu.Lock()
	epoch := c.epoch
	c.mu.Unlock()
	go func() {
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			return device.Delete(ctx, entryType, id)
		})
		c.recordActivity("delete", err)
		c.finishIf(epoch, done, err)
		if err == nil {
			c.refreshAfterMutationIf(epoch)
		}
	}()
}

// SynchronizeClock writes the host UTC time to the device and verifies it.
func (c *Controller) SynchronizeClock(done func(error)) {
	now := time.Now().UTC()
	c.mu.Lock()
	epoch := c.epoch
	c.mu.Unlock()
	go func() {
		var clock vaultkey.Clock
		err := c.useDevice(func(ctx context.Context, device session.Device) error {
			var err error
			clock, err = device.SetTime(ctx, now.Unix())
			return err
		})
		c.recordActivity("time.set", err)
		if err == nil {
			c.updateIf(epoch, func(s *Snapshot) {
				clock.UTC = true
				s.Clock = clock
				s.HasClock = true
				s.ClockErr = ""
				s.Error = nil
			})
		}
		c.finishIf(epoch, done, err)
	}()
}

// ClearActivity clears the local, secret-free Activity timeline.
func (c *Controller) ClearActivity() { c.update(func(s *Snapshot) { s.Activity = nil }) }

func (c *Controller) recordActivity(method string, err error) {
	code := ""
	ok := err == nil
	if err != nil {
		code = apperr.Classify(err).Code
	}
	c.appendActivity(method, ok, code)
}

func (c *Controller) appendActivity(method string, ok bool, code string) {
	c.update(func(s *Snapshot) {
		s.Activity = append([]ActivityEvent{{At: time.Now().UTC(), Method: method, OK: ok, Code: code}}, s.Activity...)
		if len(s.Activity) > 200 {
			s.Activity = s.Activity[:200]
		}
	})
}

// Close releases the device and stops all background work.
func (c *Controller) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.epoch++
	cancel := c.cancel
	c.cancel = nil
	c.session = nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	c.stopWatch()
	c.opMu.Lock()
	device := c.device
	c.device = nil
	c.opMu.Unlock()
	if device != nil {
		_ = device.Close()
	}
}
func (c *Controller) refreshAfterMutationIf(epoch uint64) {
	if !c.current(epoch) {
		return
	}
	c.Refresh()
	c.RefreshList("")
}

func (c *Controller) startWatch(epoch uint64) {
	c.stopWatch()
	ctx, cancel := context.WithCancel(context.Background())
	c.mu.Lock()
	if c.closed || c.epoch != epoch {
		c.mu.Unlock()
		cancel()
		return
	}
	c.watch = cancel
	c.mu.Unlock()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !c.watchStatus(epoch) {
					return
				}
			}
		}
	}()
}

func (c *Controller) stopWatch() {
	c.mu.Lock()
	cancel := c.watch
	c.watch = nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (c *Controller) watchStatus(epoch uint64) bool {
	status, err := c.readStatus()
	if err != nil {
		if isConnectionLoss(err) {
			c.disconnectWithError(epoch, err)
			return false
		}
		// Read errors on an open port are not fatal by themselves; the
		// next tick retries and the explicit Refresh reports the error.
		return true
	}
	c.updateIf(epoch, func(s *Snapshot) {
		applyStatus(s, status)
	})
	return true
}

func (c *Controller) disconnectWithError(epoch uint64, cause error) {
	c.mu.Lock()
	if c.closed || c.epoch != epoch {
		c.mu.Unlock()
		return
	}
	c.epoch++
	cancel := c.cancel
	c.cancel = nil
	c.session = nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	c.stopWatch()
	c.opMu.Lock()
	device := c.device
	c.device = nil
	c.opMu.Unlock()
	if device != nil {
		_ = device.Close()
	}

	info := apperr.Classify(cause)
	c.update(func(s *Snapshot) {
		s.State = Disconnected
		s.Disconnecting = false
		s.Hello = vaultkey.Hello{}
		s.HasHello = false
		s.Status = vaultkey.Status{}
		s.HasStatus = false
		s.Clock = vaultkey.Clock{}
		s.HasClock = false
		s.ClockErr = ""
		s.Credentials = nil
		s.TOTP = nil
		s.CredentialTotal = 0
		s.TOTPTotal = 0
		s.ListRevision++
		s.Listing = false
		s.Error = &info
	})
	c.Scan()
}

func (c *Controller) readStatus() (vaultkey.Status, error) {
	var status vaultkey.Status
	err := c.useDevice(func(ctx context.Context, device session.Device) error {
		var err error
		status, err = device.Status(ctx)
		return err
	})
	return status, err
}

func (c *Controller) readClock(epoch uint64) {
	var clock vaultkey.Clock
	err := c.useDevice(func(ctx context.Context, device session.Device) error {
		var err error
		clock, err = device.Time(ctx)
		return err
	})
	c.updateIf(epoch, func(s *Snapshot) {
		if err != nil {
			s.HasClock = false
			s.ClockErr = apperr.Classify(err).Message
			return
		}
		s.Clock = clock
		s.HasClock = true
		s.ClockErr = ""
	})
}

func (c *Controller) readList(ctx context.Context, query string) (vaultkey.ServiceList, error) {
	var result vaultkey.ServiceList
	err := c.useDeviceContext(ctx, func(inner context.Context, device session.Device) error {
		var err error
		result, err = device.ListAll(inner, query, c.opts.Timeout)
		return err
	})
	return result, err
}

func (c *Controller) useDevice(fn func(context.Context, session.Device) error) error {
	ctx, cancel := c.operationContext(c.opts.Timeout)
	defer cancel()
	return c.useDeviceContext(ctx, fn)
}

func (c *Controller) operationContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	c.mu.Lock()
	base := c.session
	c.mu.Unlock()
	if base == nil {
		base = context.Background()
	}
	return context.WithTimeout(base, timeout)
}

func (c *Controller) useDeviceContext(
	ctx context.Context,
	fn func(context.Context, session.Device) error,
) error {
	c.opMu.Lock()
	defer c.opMu.Unlock()
	if c.device == nil {
		return errNoDevice
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(ctx, c.device)
}

func (c *Controller) finishIf(epoch uint64, done func(error), err error) {
	if done == nil {
		return
	}
	c.mu.Lock()
	current := !c.closed && c.epoch == epoch
	c.mu.Unlock()
	if !current {
		return
	}
	c.opts.Post(func() { done(err) })
}

func (c *Controller) simulatorRequestAllowed() (uint64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.epoch, !c.closed && !c.closing && c.snap.Simulated &&
		c.snap.State == Authenticated
}

func (c *Controller) currentSimulator(epoch uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.closed && !c.closing && c.epoch == epoch && c.snap.Simulated &&
		c.snap.State == Authenticated
}

func (c *Controller) postSimulatorCredential(
	done func(vaultkey.SimulatorCredentialDetail, error),
	detail vaultkey.SimulatorCredentialDetail,
	err error,
) {
	if done != nil {
		c.opts.Post(func() { done(detail, err) })
	}
}

func (c *Controller) postSimulatorTOTP(
	done func(vaultkey.SimulatorTOTPDetail, error),
	detail vaultkey.SimulatorTOTPDetail,
	err error,
) {
	if done != nil {
		c.opts.Post(func() { done(detail, err) })
	}
}

func (c *Controller) setLocalError(message string) {
	info := vaultkey.ErrorInfo{
		Kind: "connection", Code: "no_port", Message: message,
		Hint:     "connect the VaultKey with a USB data cable and refresh.",
		ExitCode: vaultkey.ExitConnection,
	}
	c.update(func(s *Snapshot) { s.Error = &info })
}

func (c *Controller) update(fn func(*Snapshot)) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	fn(&c.snap)
	snapshot := c.snap.clone()
	listener := c.listener
	c.mu.Unlock()
	if listener != nil {
		c.opts.Post(func() { listener(snapshot) })
	}
}

// updateIf publishes only when epoch is still the active session.
func (c *Controller) updateIf(epoch uint64, fn func(*Snapshot)) {
	c.mu.Lock()
	if c.closed || c.epoch != epoch {
		c.mu.Unlock()
		return
	}
	fn(&c.snap)
	snapshot := c.snap.clone()
	listener := c.listener
	c.mu.Unlock()
	if listener != nil {
		c.opts.Post(func() { listener(snapshot) })
	}
}

// current reports whether epoch is still the active session.
func (c *Controller) current(epoch uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.closed && c.epoch == epoch
}

func deriveState(status vaultkey.Status, err error) State {
	if err != nil {
		return Connected
	}
	if status.Locked {
		return Locked
	}
	if status.Provisioning {
		return Authenticated
	}
	return Connected
}

func applyStatus(snapshot *Snapshot, status vaultkey.Status) {
	previous := snapshot.State
	next := deriveState(status, nil)
	snapshot.Status = status
	snapshot.HasStatus = true
	snapshot.StatusAt = time.Now()
	snapshot.State = next
	if previous == Authenticated && next != Authenticated {
		clearEntryLabels(snapshot)
	}
}

func clearEntryLabels(snapshot *Snapshot) {
	snapshot.Credentials = nil
	snapshot.TOTP = nil
	snapshot.CredentialTotal = 0
	snapshot.TOTPTotal = 0
	snapshot.Listing = false
	snapshot.ListRevision++
}

func (c *Controller) isSimulatorPort(port string) bool {
	return c.opts.SimulatorPort != "" && port == c.opts.SimulatorPort
}

func (c *Controller) describePort(port string) usbdev.Info {
	if !c.isSimulatorPort(port) {
		return usbdev.Describe(port)
	}
	return usbdev.Info{
		Found:        true,
		Port:         port,
		VID:          "simulated",
		PID:          "host",
		Serial:       "temporary host process",
		Manufacturer: "VaultKey firmware host simulator",
		Product:      "SIMULATED VaultKey rev-D",
		Interface:    "PTY (simulated CDC)",
		Class:        "simulated",
		SubClass:     "not applicable",
		Protocol:     "VKCP v1 over PTY",
		BusPath:      "host process",
	}
}

func isConnectionLoss(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, vaultkey.ErrClosed) {
		return true
	}
	info := apperr.Classify(err)
	return info.Kind == "connection" && info.Code != "port_busy"
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
