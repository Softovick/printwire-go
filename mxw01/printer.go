package mxw01

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"tinygo.org/x/bluetooth"
)

// Device is a printer seen during a BLE scan.
type Device struct {
	Name     string
	Address  string
	RSSI     int
	Services []string
}

// IsPrinter reports whether the device looks like an MXW01-family printer.
func (d Device) IsPrinter() bool {
	name := strings.ToUpper(d.Name)
	for _, known := range []string{
		"MXW01", "MXW01-1", "C9", "C17", "X1", "X2", "MXW-W5",
		"AC695X_PRINT", "JK01", "PORTABLEPRINTER", "INSTANTPRINTPLUS",
		"REKA", "HDMDT-00", "KERUI", "BH03",
	} {
		if name == known {
			return true
		}
	}
	if strings.HasPrefix(name, "MXW") {
		return true
	}
	for _, s := range d.Services {
		if strings.EqualFold(s, ServiceUUID) || strings.EqualFold(s, ServiceUUIDAlt) {
			return true
		}
	}
	return false
}

// Matches reports whether the device has the given name or address.
func (d Device) Matches(target string) bool {
	return target != "" && (strings.EqualFold(d.Name, target) || strings.EqualFold(d.Address, target))
}

// Scan scans for BLE devices until the timeout or context cancellation.
func Scan(ctx context.Context, timeout time.Duration) ([]Device, error) {
	return scan(ctx, timeout, nil)
}

func scan(ctx context.Context, timeout time.Duration, match func(Device) bool) ([]Device, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	adapter := bluetooth.DefaultAdapter
	if err := enableAdapter(); err != nil {
		return nil, fmt.Errorf("mxw01: enable BLE: %w", err)
	}

	results := make(chan bluetooth.ScanResult, 64)
	var mu sync.Mutex
	closed := false
	stop := context.AfterFunc(ctx, func() { _ = adapter.StopScan() })
	defer stop()
	timer := time.AfterFunc(timeout, func() { _ = adapter.StopScan() })
	defer timer.Stop()

	err := adapter.Scan(func(a *bluetooth.Adapter, r bluetooth.ScanResult) {
		mu.Lock()
		if !closed {
			select {
			case results <- r:
			default:
			}
		}
		mu.Unlock()
		if match != nil && match(deviceFromResult(r)) {
			_ = a.StopScan()
		}
	})
	mu.Lock()
	closed = true
	close(results)
	mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("mxw01: scan: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var out []Device
	index := make(map[string]int)
	for r := range results {
		d := deviceFromResult(r)
		if i, ok := index[d.Address]; ok {
			if d.Name != "" {
				out[i].Name = d.Name
			}
			if d.RSSI > out[i].RSSI {
				out[i].RSSI = d.RSSI
			}
			continue
		}
		index[d.Address] = len(out)
		out = append(out, d)
	}
	return out, nil
}

func deviceFromResult(r bluetooth.ScanResult) Device {
	d := Device{
		Name:    r.LocalName(),
		Address: r.Address.String(),
		RSSI:    int(r.RSSI),
	}
	for _, u := range r.AdvertisementPayload.ServiceUUIDs() {
		d.Services = append(d.Services, u.String())
	}
	return d
}

// Find returns the first printer matching target (name or address). An empty
// target returns the first MXW01-family printer found.
func Find(ctx context.Context, target string, timeout time.Duration) (Device, error) {
	match := func(d Device) bool {
		if target == "" {
			return d.IsPrinter()
		}
		return d.Matches(target)
	}
	devices, err := scan(ctx, timeout, match)
	if err != nil {
		return Device{}, err
	}
	var best *Device
	for i := range devices {
		d := &devices[i]
		if target == "" {
			if !d.IsPrinter() {
				continue
			}
		} else if !d.Matches(target) {
			continue
		}
		if best == nil || d.RSSI > best.RSSI {
			best = d
		}
	}
	if best == nil {
		if target == "" {
			target = "MXW01"
		}
		return Device{}, fmt.Errorf("mxw01: printer %q not found (powered on? disconnected from the phone app?)", target)
	}
	return *best, nil
}

// Open scans for a printer and connects to it.
func Open(target string, timeout time.Duration) (*Printer, error) {
	return OpenContext(context.Background(), target, timeout)
}

// OpenContext is Open with a context that cancels the scan.
func OpenContext(ctx context.Context, target string, timeout time.Duration) (*Printer, error) {
	device, err := Find(ctx, target, timeout)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return connect(device)
}

var (
	enableMu       sync.Mutex
	adapterReady   bool
	serviceUUID    = mustUUID(ServiceUUID)
	serviceUUIDAlt = mustUUID(ServiceUUIDAlt)
	controlUUID    = mustUUID(ControlUUID)
	notifyUUID     = mustUUID(NotifyUUID)
	dataUUID       = mustUUID(DataUUID)
)

func enableAdapter() error {
	enableMu.Lock()
	defer enableMu.Unlock()
	if adapterReady {
		return nil
	}
	if err := bluetooth.DefaultAdapter.Enable(); err != nil {
		return err
	}
	adapterReady = true
	return nil
}

func mustUUID(s string) bluetooth.UUID {
	u, err := bluetooth.ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return u
}

func connect(device Device) (*Printer, error) {
	adapter := bluetooth.DefaultAdapter

	mac, err := bluetooth.ParseMAC(device.Address)
	if err != nil {
		return nil, fmt.Errorf("mxw01: parse address %q: %w", device.Address, err)
	}
	address := bluetooth.Address{MACAddress: bluetooth.NewMACAddress(mac, false)}

	dev, err := adapter.Connect(address, bluetooth.ConnectionParams{})
	if err != nil {
		return nil, fmt.Errorf("mxw01: connect: %w", err)
	}
	p := &Printer{
		dev:     dev,
		notes:   make(chan Notification, 64),
		waiters: make(map[*waiter]struct{}),
		done:    make(chan struct{}),
	}

	var services []bluetooth.DeviceService
	for _, u := range []bluetooth.UUID{serviceUUID, serviceUUIDAlt} {
		services, err = dev.DiscoverServices([]bluetooth.UUID{u})
		if err == nil && len(services) > 0 {
			break
		}
	}
	if len(services) == 0 {
		_ = dev.Disconnect()
		if err != nil {
			return nil, fmt.Errorf("mxw01: discover service: %w", err)
		}
		return nil, fmt.Errorf("mxw01: printer service not found")
	}

	chars, err := services[0].DiscoverCharacteristics([]bluetooth.UUID{controlUUID, notifyUUID, dataUUID})
	if err != nil {
		_ = dev.Disconnect()
		return nil, fmt.Errorf("mxw01: discover characteristics: %w", err)
	}
	for _, c := range chars {
		switch c.UUID() {
		case controlUUID:
			p.control = c
		case notifyUUID:
			p.notify = c
		case dataUUID:
			p.data = c
		}
	}
	if p.control.UUID() != controlUUID || p.notify.UUID() != notifyUUID || p.data.UUID() != dataUUID {
		_ = dev.Disconnect()
		return nil, fmt.Errorf("mxw01: printer characteristics not found")
	}

	if err := p.notify.EnableNotifications(func(buf []byte) {
		if n, ok := ParseNotification(buf); ok {
			select {
			case p.notes <- n:
			default:
			}
		}
	}); err != nil {
		_ = dev.Disconnect()
		return nil, fmt.Errorf("mxw01: subscribe notifications: %w", err)
	}
	go p.dispatch()
	return p, nil
}

// Printer is a connected MXW01 printer.
type Printer struct {
	dev      bluetooth.Device
	control  bluetooth.DeviceCharacteristic
	notify   bluetooth.DeviceCharacteristic
	data     bluetooth.DeviceCharacteristic
	notes    chan Notification
	mu       sync.Mutex
	waiters  map[*waiter]struct{}
	done     chan struct{}
	closeOne sync.Once
}

type waiter struct {
	ch chan Notification
}

func (p *Printer) dispatch() {
	for {
		select {
		case n := <-p.notes:
			p.mu.Lock()
			for w := range p.waiters {
				select {
				case w.ch <- n:
				default:
				}
			}
			p.mu.Unlock()
		case <-p.done:
			return
		}
	}
}

func (p *Printer) addWaiter() *waiter {
	w := &waiter{ch: make(chan Notification, 8)}
	p.mu.Lock()
	p.waiters[w] = struct{}{}
	p.mu.Unlock()
	return w
}

func (p *Printer) removeWaiter(w *waiter) {
	p.mu.Lock()
	delete(p.waiters, w)
	p.mu.Unlock()
}

func (p *Printer) wait(w *waiter, command byte, timeout time.Duration) ([]byte, error) {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case n := <-w.ch:
			if n.Command == command {
				return n.Payload, nil
			}
		case <-timer.C:
			return nil, fmt.Errorf("%w: waiting for %#02x", ErrTimeout, command)
		case <-p.done:
			return nil, ErrNotConnected
		}
	}
}

func (p *Printer) request(command byte, payload []byte, timeout time.Duration) ([]byte, error) {
	return p.requestTail(command, payload, 0xFF, timeout)
}

func (p *Printer) requestTail(command byte, payload []byte, tail byte, timeout time.Duration) ([]byte, error) {
	w := p.addWaiter()
	defer p.removeWaiter(w)
	if err := p.sendControlTail(command, payload, tail); err != nil {
		return nil, err
	}
	return p.wait(w, command, timeout)
}

func (p *Printer) sendControl(command byte, payload []byte) error {
	return p.sendControlTail(command, payload, 0xFF)
}

func (p *Printer) sendControlTail(command byte, payload []byte, tail byte) error {
	if _, err := p.control.WriteWithoutResponse(FrameTail(command, payload, tail)); err != nil {
		return fmt.Errorf("mxw01: command %#02x: %w", command, err)
	}
	return nil
}

// Close unsubscribes and disconnects.
func (p *Printer) Close() error {
	p.closeOne.Do(func() {
		close(p.done)
		_ = p.notify.EnableNotifications(nil)
	})
	return p.dev.Disconnect()
}

// Status reads the printer state.
func (p *Printer) Status() (Status, error) {
	payload, err := p.request(CmdStatus, []byte{0}, 3*time.Second)
	if err != nil {
		return Status{}, err
	}
	return parseStatus(payload)
}

// Battery reads the battery percentage (command AB). The supply value in
// Status is not a charge percentage: it sags while the head is drawing power.
func (p *Printer) Battery() (int, error) {
	payload, err := p.request(CmdBattery, []byte{0}, 3*time.Second)
	if err != nil {
		return 0, err
	}
	if len(payload) == 0 {
		return 0, fmt.Errorf("mxw01: empty battery reply")
	}
	return int(payload[0]), nil
}

// Version reads the firmware version string.
func (p *Printer) Version() (string, error) {
	payload, err := p.request(CmdVersion, []byte{0}, 3*time.Second)
	if err != nil {
		return "", err
	}
	if i := indexByte(payload, 0); i >= 0 {
		payload = payload[:i]
	}
	return string(payload), nil
}

// PrintType reads the printer type code.
func (p *Printer) PrintType() (byte, error) {
	payload, err := p.request(CmdPrintType, []byte{0}, 3*time.Second)
	if err != nil {
		return 0, err
	}
	if len(payload) == 0 {
		return 0, fmt.Errorf("mxw01: empty print-type reply")
	}
	return payload[0], nil
}

// SetIntensity sets the print-head energy (0..MaxIntensity).
func (p *Printer) SetIntensity(value byte) error {
	if value > MaxIntensity {
		return fmt.Errorf("%w: intensity 0x%02x > 0x%02x", ErrUnsupported, value, MaxIntensity)
	}
	if err := p.sendControl(CmdIntensity, []byte{value}); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	return nil
}

// Cancel asks the printer to cancel the current job.
func (p *Printer) Cancel() error {
	if err := p.sendControl(CmdCancel, []byte{0}); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	return nil
}

// KeepAlive resets the printer's ten-minute sleep timer by reading status at
// the given interval. It returns when ctx is cancelled.
func (p *Printer) KeepAlive(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if _, err := p.Status(); err != nil {
				return err
			}
		}
	}
}

func indexByte(b []byte, v byte) int {
	for i, x := range b {
		if x == v {
			return i
		}
	}
	return -1
}
