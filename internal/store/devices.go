package store

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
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
	Report   *DeviceReport
	Reported *time.Time
}

// DeviceReport is all the cell keeps of what a device says about itself. A
// nil value is one the device could not tell.
type DeviceReport struct {
	Name      string     `json:"name"`
	Vendor    string     `json:"vendor,omitempty"`
	Model     string     `json:"model,omitempty"`
	Serial    string     `json:"serial,omitempty"`
	OS        string     `json:"os"`
	Version   string     `json:"version,omitempty"`
	Encrypted *bool      `json:"encrypted,omitempty"`
	Updated   *time.Time `json:"updated,omitempty"`
	Restart   *bool      `json:"restart,omitempty"`
	Size      int64      `json:"size,omitempty"`
	Free      int64      `json:"free,omitempty"`
}

var (
	// ErrNoDevice is a device, or a key of one, the cell does not know.
	ErrNoDevice = errors.New("no such device")
	// ErrNoDeviceCode is a code that was used, ran out or never was.
	ErrNoDeviceCode = errors.New("no such device code")
)

const deviceCols = "id, person, person_id, host, key, joined_at, seen_at, report, reported_at"

func scanDevice(row pgx.CollectableRow) (Device, error) {
	var d Device
	err := row.Scan(&d.ID, &d.Person, &d.PersonID, &d.Host, &d.Key, &d.Joined, &d.Seen, &d.Report, &d.Reported)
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
// the given id and key. One that person had already keeps its id.
func (d *DB) JoinDevice(ctx context.Context, code, id, host, key string) (Device, error) {
	dev, err := d.oneDevice(ctx, `with c as (delete from device_codes where code = $1 and until >= now() returning person_id, person)
		insert into devices (id, person, person_id, host, key) select $2, person, person_id, $3, $4 from c
		on conflict (person_id, host) do update set person = excluded.person, key = excluded.key, joined_at = now(), seen_at = now(), report = null, reported_at = null
		returning `+deviceCols, code, id, host, key)
	if errors.Is(err, ErrNoDevice) {
		return Device{}, ErrNoDeviceCode
	}
	return dev, err
}

// SeenDevice notes that the device with key called, and what it reported
// if report is not nil.
func (d *DB) SeenDevice(ctx context.Context, key string, report *DeviceReport) (Device, error) {
	if report == nil {
		return d.oneDevice(ctx, "update devices set seen_at = now() where key = $1 returning "+deviceCols, key)
	}
	return d.oneDevice(ctx, "update devices set seen_at = now(), report = $2, reported_at = now() where key = $1 returning "+deviceCols, key, report)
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
}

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
	if c, ok := m.devices.codes[code]; !ok || c.until.Before(time.Now()) {
		return ErrNoDeviceCode
	}
	return nil
}

func (m *Memory) JoinDevice(_ context.Context, code, id, host, key string) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.devices.codes[code]
	if !ok || c.until.Before(time.Now()) {
		return Device{}, ErrNoDeviceCode
	}
	delete(m.devices.codes, code)
	now := time.Now().UTC()
	dev := Device{ID: id, Person: c.person, PersonID: c.personID, Host: host, Key: key, Joined: now, Seen: now}
	if i := slices.IndexFunc(m.devices.list, func(d Device) bool { return d.PersonID == c.personID && d.Host == host }); i >= 0 {
		dev.ID = m.devices.list[i].ID
		m.devices.list[i] = dev
		return dev, nil
	}
	m.devices.list = append(m.devices.list, dev)
	return dev, nil
}

func (m *Memory) SeenDevice(_ context.Context, key string, report *DeviceReport) (Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := slices.IndexFunc(m.devices.list, func(d Device) bool { return d.Key == key })
	if i < 0 {
		return Device{}, ErrNoDevice
	}
	d := &m.devices.list[i]
	d.Seen = time.Now().UTC()
	if report != nil {
		d.Report, d.Reported = report, &d.Seen
	}
	return *d, nil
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
