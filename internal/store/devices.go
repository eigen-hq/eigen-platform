package store

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/eigen-hq/eigen-platform/internal/device"
)

// Device is a person's computer that joined the cell (E-623).
type Device struct {
	ID       string
	Person   string
	PersonID string
	// Host is the hardware's id: the same person's computer joining again
	// is the same device.
	Host string
	// Key is the hash of the key the device reports with.
	Key    string
	Joined time.Time
	Seen   time.Time
	// Report is what the device said last; nil until it did.
	Report   *device.Report
	Reported *time.Time
	Care     DeviceCare
}

// DeviceCare is what people and the cell's rules decided about a device
// (E-830).
type DeviceCare struct {
	// Lost is since when it is reported lost, and by whom.
	Lost   *time.Time `json:"lost,omitempty"`
	LostBy string     `json:"lostBy,omitempty"`
	// Left is since when its person's account is closed (E-898); Back that
	// the company has it again: it unlocks, then leaves the list.
	Left *time.Time `json:"left,omitempty"`
	Back bool       `json:"back,omitempty"`
	// Erase is asked until the device answers that it starts; Erased is
	// when it did.
	Erase   bool       `json:"erase,omitempty"`
	EraseBy string     `json:"eraseBy,omitempty"`
	Erased  *time.Time `json:"erased,omitempty"`
	// Due is, by what is wrong, from when it keeps the company's apps
	// closed; Told how much of that its person has heard.
	Due  map[string]time.Time `json:"due,omitempty"`
	Told int                  `json:"told,omitempty"`
	// Allowed is who lets it in all the same.
	Allowed string `json:"allowed,omitempty"`
	// WiFi names the Wi-Fi password it was given last (E-861).
	WiFi string `json:"wifi,omitempty"`
}

var (
	// ErrNoDevice is a device, or a key of one, the cell does not know.
	ErrNoDevice = errors.New("no such device")
	// ErrNoDeviceCode is a code that was used, ran out or never was.
	ErrNoDeviceCode = errors.New("no such device code")
)

const deviceCols = "id, person, person_id, host, key, joined_at, seen_at, report, reported_at, care"

func scanDevice(row pgx.CollectableRow) (Device, error) {
	var d Device
	err := row.Scan(&d.ID, &d.Person, &d.PersonID, &d.Host, &d.Key, &d.Joined, &d.Seen, &d.Report, &d.Reported, &d.Care)
	d.Joined, d.Seen = d.Joined.UTC(), d.Seen.UTC()
	if d.Reported != nil {
		t := d.Reported.UTC()
		d.Reported = &t
	}
	return d, err
}

// oneDevice is the row of a query that names one device.
func (d *DB) oneDevice(ctx context.Context, query string, args ...any) (Device, error) {
	if err := d.migrate(ctx); err != nil {
		return Device{}, err
	}
	rows, _ := d.pool.Query(ctx, query, args...)
	dev, err := pgx.CollectExactlyOneRow(rows, scanDevice)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrNoDevice
	}
	return dev, err
}

// AddDeviceCode keeps the hash of a code that lets one computer of the
// person join until then. Codes that ran out go.
func (d *DB) AddDeviceCode(ctx context.Context, code, personID, person string, until time.Time) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "delete from device_codes where until < now()"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "insert into device_codes (code, person_id, person, until) values ($1, $2, $3, $4)", code, personID, person, until)
		return err
	})
}

// CheckDeviceCode is ErrNoDeviceCode unless a computer can join with code.
func (d *DB) CheckDeviceCode(ctx context.Context, code string) error {
	if err := d.migrate(ctx); err != nil {
		return err
	}
	var ok bool
	if err := d.pool.QueryRow(ctx, "select exists (select from device_codes where code = $1 and until >= now())", code).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNoDeviceCode
	}
	return nil
}

// JoinDevice uses up code and makes the computer host its person's, with
// the given id and key. One that person had already keeps its id, and stays
// lost if it was: only a computer erased since starts over.
func (d *DB) JoinDevice(ctx context.Context, code, id, host, key string) (Device, error) {
	dev, err := d.oneDevice(ctx, `with c as (delete from device_codes where code = $1 and until >= now() returning person_id, person)
		insert into devices (id, person, person_id, host, key) select $2, person, person_id, $3, $4 from c
		on conflict (person_id, host) do update set person = excluded.person, key = excluded.key, joined_at = now(), seen_at = now(), report = null, reported_at = null,
			care = case when devices.care ? 'erased' then '{}' else devices.care end
		returning `+deviceCols, code, id, host, key)
	if errors.Is(err, ErrNoDevice) {
		return Device{}, ErrNoDeviceCode
	}
	return dev, err
}

// SeenDevice notes that the device with key called, and what it reported
// if report is not nil.
func (d *DB) SeenDevice(ctx context.Context, key string, report *device.Report) (Device, error) {
	if report == nil {
		return d.oneDevice(ctx, "update devices set seen_at = now() where key = $1 returning "+deviceCols, key)
	}
	return d.oneDevice(ctx, "update devices set seen_at = now(), report = $2, reported_at = now() where key = $1 returning "+deviceCols, key, report)
}

// ChangeDevice changes what is decided about a device, only one of the
// person when personID is not empty; an error of change leaves it.
func (d *DB) ChangeDevice(ctx context.Context, id, personID string, change func(*Device) error) (Device, error) {
	if err := d.migrate(ctx); err != nil {
		return Device{}, err
	}
	var dev Device
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, "select "+deviceCols+" from devices where id = $1 and ($2 = '' or person_id = $2) for update", id, personID)
		var err error
		if dev, err = pgx.CollectExactlyOneRow(rows, scanDevice); errors.Is(err, pgx.ErrNoRows) {
			return ErrNoDevice
		} else if err != nil {
			return err
		}
		if err := change(&dev); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "update devices set care = $2 where id = $1", id, dev.Care)
		return err
	})
	return dev, err
}

// Devices are the person's devices, everybody's when personID is empty.
func (d *DB) Devices(ctx context.Context, personID string) ([]Device, error) {
	if err := d.migrate(ctx); err != nil {
		return nil, err
	}
	rows, _ := d.pool.Query(ctx, "select "+deviceCols+" from devices where $1 = '' or person_id = $1 order by person, joined_at, id", personID)
	return pgx.CollectRows(rows, scanDevice)
}

// RemoveDevice forgets a device, only one of the person when personID is
// not empty.
func (d *DB) RemoveDevice(ctx context.Context, id, personID string) (Device, error) {
	return d.oneDevice(ctx, "delete from devices where id = $1 and ($2 = '' or person_id = $2) returning "+deviceCols, id, personID)
}

// memDevices is what Memory keeps of devices.
type memDevices struct {
	list  []Device
	codes map[string]memDeviceCode
	clock func() time.Time
}

func (d *memDevices) now() time.Time {
	if d.clock != nil {
		return d.clock()
	}
	return time.Now()
}

// DeviceClock has the devices of a test live by its clock.
func (m *Memory) DeviceClock(now func() time.Time) { m.devices.clock = now }

type memDeviceCode struct {
	personID, person string
	until            time.Time
}

func (m *Memory) AddDeviceCode(_ context.Context, code, personID, person string, until time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.devices.codes == nil {
		m.devices.codes = map[string]memDeviceCode{}
	}
	m.devices.codes[code] = memDeviceCode{personID, person, until}
	return nil
}

func (m *Memory) CheckDeviceCode(_ context.Context, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.devices.codes[code]; !ok || c.until.Before(m.devices.now()) {
		return ErrNoDeviceCode
	}
	return nil
}

func (m *Memory) JoinDevice(_ context.Context, code, id, host, key string) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.devices.codes[code]
	if !ok || c.until.Before(m.devices.now()) {
		return Device{}, ErrNoDeviceCode
	}
	delete(m.devices.codes, code)
	now := m.devices.now().UTC()
	dev := Device{ID: id, Person: c.person, PersonID: c.personID, Host: host, Key: key, Joined: now, Seen: now}
	if i := slices.IndexFunc(m.devices.list, func(d Device) bool { return d.PersonID == c.personID && d.Host == host }); i >= 0 {
		dev.ID = m.devices.list[i].ID
		if c := m.devices.list[i].Care; c.Erased == nil {
			dev.Care = c
		}
		m.devices.list[i] = dev
		return dev, nil
	}
	m.devices.list = append(m.devices.list, dev)
	return dev, nil
}

func (m *Memory) SeenDevice(_ context.Context, key string, report *device.Report) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.devices.list, func(d Device) bool { return d.Key == key })
	if i < 0 {
		return Device{}, ErrNoDevice
	}
	d := &m.devices.list[i]
	d.Seen = m.devices.now().UTC()
	if report != nil {
		d.Report, d.Reported = report, &d.Seen
	}
	return *d, nil
}

func (m *Memory) ChangeDevice(_ context.Context, id, personID string, change func(*Device) error) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.devices.list, func(d Device) bool { return d.ID == id && (personID == "" || d.PersonID == personID) })
	if i < 0 {
		return Device{}, ErrNoDevice
	}
	d := m.devices.list[i]
	d.Care.Due = maps.Clone(d.Care.Due)
	if err := change(&d); err != nil {
		return Device{}, err
	}
	m.devices.list[i].Care = d.Care
	return d, nil
}

func (m *Memory) Devices(_ context.Context, personID string) ([]Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Device
	for _, d := range m.devices.list {
		if personID == "" || d.PersonID == personID {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b Device) int {
		return cmp.Or(strings.Compare(a.Person, b.Person), a.Joined.Compare(b.Joined), strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

func (m *Memory) RemoveDevice(_ context.Context, id, personID string) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.devices.list, func(d Device) bool { return d.ID == id && (personID == "" || d.PersonID == personID) })
	if i < 0 {
		return Device{}, ErrNoDevice
	}
	d := m.devices.list[i]
	m.devices.list = slices.Delete(m.devices.list, i, i+1)
	return d, nil
}
