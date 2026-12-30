package api

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// The emergency sheet (E-905): one page a person keeps outside the cell and
// opens on the day the cell is gone. It says in plain words what to do, and
// its code gives the installer of the new cell all it needs: the domain, the
// place of the backups with its login, and the key that opens them. Before,
// each of these lay somewhere else, most of them only in the lost cell.

var (
	emergencyPage = paper("emergency", "emergency", nil)
	// movingPage is the same for a move to a new server (E-1862): the steps
	// from where this cell stops, and the way back.
	movingPage = paper("emergency", "moving", nil)
)

type emergencySheet struct {
	Company, Domain, Console, Address string
	// Named: the address comes from the naming service and moves by itself.
	Named                    bool
	Command, Code            string
	Where, Folder, Key, Made string
	By                       string
	Copies                   []string
	// Entries and Olds are for a move: the DNS entries to change, and this
	// server's addresses in them.
	Entries []moveEntry
	Olds    []string
	// Joined are the machines that joined this server: its end does not reach
	// them any more once it stopped.
	Joined []string
}

// createEmergencySheet answers the sheet as a file. It holds the key to
// every backup, so only an admin gets it, on record; an agent or assistant
// gets a link for them (x-for-person). Nothing of it is kept but when and by
// whom it was made.
func (s *Server) createEmergencySheet(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	target, err := s.backupTarget(ctx)
	if err != nil {
		return err
	}
	if !target.Configured {
		return errorf(http.StatusConflict, "There are no backups to come back from yet | The emergency sheet restores a lost cell from its backups, and yours have no place outside the cell. | Set one first (setBackupTarget)")
	}
	if host, err := s.hostOf(ctx, target); err != nil {
		return err
	} else if host != "" {
		return errorf(http.StatusConflict, "You need no emergency sheet | %s runs this cell for you and keeps what it takes to restore it. | If the cell is ever gone, write to them.", host)
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, types.NamespacedName{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, &sec); err != nil {
		return err
	}
	lines, err := s.recoveryLines(ctx, cfg, sec.Data)
	if err != nil {
		return err
	}
	code, err := recoveryCode(lines)
	if err != nil {
		return err
	}
	company, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return err
	}
	lang, err := s.paperLanguage(ctx, w)
	if err != nil {
		return err
	}
	now := s.now().UTC().Truncate(time.Second)
	sheet := emergencySheet{Company: company, Domain: cfg.Domain, Console: cfg.Host("console"), Address: cfg.PublicAddress, Named: cfg.Wildcard,
		Command: "curl -fsSL " + cell.InstallerURL + " | sudo bash", Code: code,
		Where: target.Where, Folder: string(sec.Data["root"]), Key: string(sec.Data["password"]), Made: say.Day(lang, now), By: c.Username}
	for _, p := range target.Places {
		sheet.Copies = append(sheet.Copies, cmp.Or(p.Title, p.Name)+": "+p.Where)
	}
	words, file := emergencyPage, "emergency-sheet-"
	keep := map[string]string{cell.SheetAtKey: now.Format(time.RFC3339), cell.SheetByKey: c.Username, cell.SheetForKey: sheetFor(cfg, sec.Data)}
	switch what := r.URL.Query().Get("for"); what {
	case "", "loss":
	case "move":
		words, file = movingPage, "move-"
		o, err := s.ownMail(ctx)
		if err != nil {
			return err
		}
		mail := ""
		if o != nil {
			mail = o.domain
		}
		if sheet.Entries, err = s.moveEntries(ctx, cfg, mail); err != nil {
			return err
		}
		var nodes corev1.NodeList
		if err := s.Kube.List(ctx, &nodes); err != nil {
			return err
		}
		names := serverLast(nodes.Items)
		sheet.Joined = names[:max(len(names)-1, 0)]
		keep[cell.MovePageKey] = strings.Join(append([]string{keep[cell.SheetForKey]}, entryLines(sheet.Entries)...), "\n")
		for _, e := range sheet.Entries {
			if !slices.Contains(sheet.Olds, e.Old) {
				sheet.Olds = append(sheet.Olds, e.Old)
			}
		}
	default:
		return errorf(http.StatusBadRequest, "There is no such page | It is for a lost cell or for a move. | Leave out what it is for, or ask for the move. | raw: for is loss or move, not %q", what)
	}
	var page bytes.Buffer
	if err := words[lang].Execute(&page, sheet); err != nil {
		return err
	}
	if err := s.patchConfig(ctx, cell.BackupSettings, keep); err != nil {
		return err
	}
	affects(ctx, "backup-target")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file+cfg.Domain+`.html"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(page.Bytes())
	return nil
}

// recoveryLines are the settings a new cell needs to take the lost one's
// place: recovery_settings in deploy/lib.sh lists what the installer takes,
// and TestEmergencySheet holds both together. The key of the backup gateway
// stays out: a new cell makes its own.
func (s *Server) recoveryLines(ctx context.Context, cfg cell.Config, target map[string][]byte) ([]string, error) {
	var out []string
	add := func(k, v string) {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	if cfg.Wildcard {
		var name corev1.Secret
		if err := s.Kube.Get(ctx, types.NamespacedName{Namespace: cell.NamesSecretNamespace, Name: cell.NamesSecret}, &name); err != nil {
			return nil, err
		}
		add("CELL_NAMES_URL", string(name.Data["url"]))
		add("CELL_NAMES_LABEL", string(name.Data["label"]))
		add("CELL_NAMES_DOMAIN", cfg.Domain)
		add("CELL_NAMES_TOKEN", string(name.Data["token"]))
	} else {
		add("CELL_DOMAIN", cfg.Domain)
		add("CELL_TLS", cfg.TLS)
	}
	add("CELL_ACME_EMAIL", cfg.ACMEEmail)
	add("CELL_APPS_DOMAIN", cfg.AppsDomain)
	add("CELL_LOST_ADDRESS", cfg.PublicAddress)
	add("CELL_BACKUP_PASSWORD", string(target["password"]))
	for _, kv := range [][2]string{{"CONF", "rclone.conf"}, {"ROOT", "root"}, {"PREFIX", "prefix"}, {"HOST_KEYS", "knownHosts"}, {"KEY", "privateKey"}} {
		add("CELL_TARGET_"+kv[0], base64.StdEncoding.EncodeToString(target[kv[1]]))
	}
	for _, l := range out {
		if strings.ContainsAny(l, "\r\n") {
			k, _, _ := strings.Cut(l, "=")
			return nil, fmt.Errorf("%s holds a line break", k)
		}
	}
	return out, nil
}

// recoveryCode packs the lines for one paste: the installer opens it with
// what every server has, gzip and base64 (recovery_open in deploy/lib.sh).
func recoveryCode(lines []string) (string, error) {
	var b bytes.Buffer
	z, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := z.Write([]byte(strings.Join(lines, "\n") + "\n")); err != nil {
		return "", err
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b.Bytes()), nil
}

// hostOf is who hosts the cell and keeps its backups, "" when the company
// does: then nobody else can bring it back.
func (s *Server) hostOf(ctx context.Context, t cell.BackupTarget) (string, error) {
	cm, err := s.systemConfig(ctx, cell.HostingProfile)
	if err != nil || cm == nil {
		return "", err
	}
	h, err := cell.ReadHosting(cm.Data)
	if err != nil || !h.HostsTarget(t.Where) {
		return "", err
	}
	return h.PlanName, nil
}

// sheetFor is what a sheet leads to: the machine the cell runs on now (a cell
// brought back runs on another), and the place of the backups with its login.
// Only the sheet itself may tell that login, so this is a fingerprint of it.
func sheetFor(cfg cell.Config, target map[string][]byte) string {
	mac := hmac.New(sha256.New, target["password"])
	for _, v := range [][]byte{[]byte(cfg.PublicAddress), target["rclone.conf"], target["root"], target["prefix"], target["knownHosts"], target["privateKey"]} {
		_, _ = fmt.Fprintf(mac, "%d:%s", len(v), v)
	}
	return hex.EncodeToString(mac.Sum(nil))
}

// sheetOf tells whether the cell needs an emergency sheet and has one that
// still works. Nil while there are no backups, or while a host keeps them.
func (s *Server) sheetOf(ctx context.Context, t cell.BackupTarget) (*cell.EmergencySheet, error) {
	if !t.Configured {
		return nil, nil
	}
	if host, err := s.hostOf(ctx, t); err != nil || host != "" {
		return nil, err
	}
	sheet := &cell.EmergencySheet{}
	cm, err := s.systemConfig(ctx, cell.BackupSettings)
	if err != nil || cm == nil {
		return sheet, err
	}
	if at, err := time.Parse(time.RFC3339, cm.Data[cell.SheetAtKey]); err == nil {
		sheet.At, sheet.By = &at, cm.Data[cell.SheetByKey]
		cfg, err := cell.LoadConfig(ctx, s.Kube)
		if err != nil {
			return nil, err
		}
		var sec corev1.Secret
		if err := s.Kube.Get(ctx, types.NamespacedName{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, &sec); apierrors.IsNotFound(err) {
			return sheet, nil // it leads to nothing
		} else if err != nil {
			return nil, err
		}
		sheet.Current = cm.Data[cell.SheetForKey] == sheetFor(cfg, sec.Data)
	}
	return sheet, nil
}

// entryLines name what a page for a move says about each DNS entry.
func entryLines(entries []moveEntry) (out []string) {
	for _, e := range entries {
		out = append(out, e.Type+" "+e.Name+" "+e.Old)
	}
	return out
}

// movePageOf tells whether somebody saved the page for the new server, and
// whether it still says all it has to: where the backups lie, and every DNS
// entry there is now. An entry too many does no harm, and one goes missing
// whenever a name server is slow. An emergency sheet is none (E-1862).
func (s *Server) movePageOf(ctx context.Context, cfg cell.Config, entries []moveEntry) (saved, current bool, err error) {
	cm, err := s.systemConfig(ctx, cell.BackupSettings)
	if err != nil || cm == nil || cm.Data[cell.MovePageKey] == "" {
		return false, false, err
	}
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, types.NamespacedName{Namespace: cell.SystemNamespace, Name: cell.BackupTargetSecret}, &sec); err != nil {
		return true, false, client.IgnoreNotFound(err)
	}
	page := strings.Split(cm.Data[cell.MovePageKey], "\n")
	return true, page[0] == sheetFor(cfg, sec.Data) && !slices.ContainsFunc(entryLines(entries), func(l string) bool { return !slices.Contains(page[1:], l) }), nil
}
