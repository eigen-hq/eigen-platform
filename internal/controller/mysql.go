package controller

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"slices"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An app's MariaDB or MySQL (E-301): Deployment, Service and volume
// cell-mysql in its namespace, running the engine's official image. Its
// first start makes the app's user and database from Secret cell-mysql
// (username, password) and root from Secret cell-mysql-root. A
// backup takes a dump into the app's restic snapshot; a restore loads it
// while the app is stopped, the database running.
const (
	mysqlName = "cell-mysql"
	// mysqlRoot holds the root password, which only the platform's dump
	// and load use.
	mysqlRoot = "cell-mysql-root"
	// mysqlTLS holds the server's own certificate and key (E-425): the
	// server serves it, and the platform's root logins trust it alone.
	mysqlTLS = "cell-mysql-tls"
	// mysqlTLSPath is where the server and the dump jobs find it.
	mysqlTLSPath = "/etc/mysql/cell-tls"
	mysqlPort    = 3306
	// mysqlOutsidePort is the way in for clients outside the cell
	// (E-429): a relay in the server's pod hands each connection on from
	// 127.0.0.1, where the server admits only their outside_ logins.
	mysqlOutsidePort = 3307
	// dumpStage holds the dump in a backup or restore job; a claim name
	// never starts with a dot.
	dumpStage = resticDataRoot + "/.database"
)

// mysqlAddr is the server of the app in ns, by the name its certificate
// carries, so every TLS login checks the same host.
func mysqlAddr(ns string) string {
	return fmt.Sprintf("%s.%s.svc.cluster.local:%d", mysqlName, ns, mysqlPort)
}

// labelDatabase marks the database's Deployment, pods and volume: restic
// leaves the volume (it takes the dump), a restore leaves the database
// running to load it.
var labelDatabase = cellv1.GroupVersion.Group + "/database"

// annEngine on the volume names the engine whose files it holds.
var annEngine = cellv1.GroupVersion.Group + "/engine"

// MariaDBImage and MySQLImage are the engines' images, set once at start
// from MARIADB_IMAGE and MYSQL_IMAGE (pinned by digest, E-76).
var MariaDBImage, MySQLImage string

// mysqlEngine is what differs between the two: image, client tools and
// the prefix of the image's variables.
type mysqlEngine struct {
	image, client, dump, env string
	// verify is the client option that checks the server's certificate.
	verify string
	// upgrade makes a newer server upgrade the data files of an older one
	// at its start; MySQL does that by itself.
	upgrade []corev1.EnvVar
	// args of the server: MySQL keeps a binary log for 30 days by default,
	// which fills a small volume; the dump is the way back, not the log.
	args []string
	// limit ends a session's statements after 100 s (on MySQL only its
	// reads), for direct SQL (E-603).
	limit string
}

func engineOf(app *cellv1.App) mysqlEngine {
	if app.Spec.Needs.Database.Engine == "mariadb" {
		return mysqlEngine{image: MariaDBImage, client: "mariadb", dump: "mariadb-dump", env: "MARIADB_", verify: "ssl-verify-server-cert", limit: "max_statement_time = 100",
			upgrade: []corev1.EnvVar{{Name: "MARIADB_AUTO_UPGRADE", Value: "1"}}}
	}
	return mysqlEngine{image: MySQLImage, client: "mysql", dump: "mysqldump", env: "MYSQL_", verify: "ssl-mode=VERIFY_IDENTITY", args: []string{"--skip-log-bin"},
		limit: "max_execution_time = 100000"}
}

// mysqlUser is the app's user: MySQL takes at most 32 characters, and
// root is the server's.
func mysqlUser(app *cellv1.App) string {
	u := dbName(app)
	if u == "root" {
		u = "app_root"
	}
	if len(u) > 32 {
		u = u[:32]
	}
	return u
}

// ensureMySQL runs the app's MariaDB or MySQL until it answers and returns
// what templates see as .database, also while it still starts, or removes the
// server of an app that no longer has one (its volume and credentials stay,
// like a database's).
func (r *AppReconciler) ensureMySQL(ctx context.Context, app *cellv1.App) (map[string]any, string, error) {
	ns := Namespace(app.Name)
	if !app.MySQL() {
		return nil, "", r.dropMySQL(ctx, ns)
	}
	// The server's own schemas are no app's.
	if slices.Contains([]string{"mysql", "sys", "information_schema", "performance_schema"}, dbName(app)) {
		return nil, "an app named " + app.Name + " cannot have a MariaDB or MySQL database: the server has a schema of that name", nil
	}
	if slices.ContainsFunc(app.Spec.Needs.Volumes, func(v cellv1.Volume) bool { return v.Name == mysqlName }) {
		return nil, "volume " + mysqlName + " is the database's: give the app's volume another name", nil
	}
	// A volume an earlier app of the namespace left holds another engine's
	// files: neither server reads the other's.
	var pvc corev1.PersistentVolumeClaim
	err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: mysqlName}, &pvc)
	if client.IgnoreNotFound(err) != nil {
		return nil, "", err
	}
	if e := pvc.Annotations[annEngine]; err == nil && e != app.Spec.Needs.Database.Engine {
		return nil, fmt.Sprintf("volume %s holds a %s database, not %s: remove it to start afresh", mysqlName, cmp.Or(e, "database of unknown engine"), app.Spec.Needs.Database.Engine), nil
	}
	// Its own Secret: one a Postgres of the namespace left stays Postgres's.
	// The root password apart: a chart may take the app's Secret whole.
	cred, err := r.ensureSecret(ctx, ns, mysqlName, corev1.SecretTypeOpaque,
		map[string]string{"username": mysqlUser(app), "password": token()})
	if err != nil {
		return nil, "", err
	}
	if _, err := r.ensureSecret(ctx, ns, mysqlRoot, corev1.SecretTypeOpaque, map[string]string{"rootPassword": token()}); err != nil {
		return nil, "", err
	}
	if err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: mysqlTLS}, &corev1.Secret{}); apierrors.IsNotFound(err) {
		crt, key, err := serverCert(mysqlName, mysqlName+"."+ns, mysqlName+"."+ns+".svc", mysqlName+"."+ns+".svc.cluster.local")
		if err != nil {
			return nil, "", err
		}
		if _, err := r.ensureSecret(ctx, ns, mysqlTLS, corev1.SecretTypeTLS, map[string]string{corev1.TLSCertKey: crt, corev1.TLSPrivateKeyKey: key}); err != nil {
			return nil, "", err
		}
	} else if err != nil {
		return nil, "", err
	}
	applied, err := r.apply(ctx, mysqlWorkload(app)...)
	if err != nil {
		return nil, "", err
	}
	var d appsv1.Deployment
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(findKind(applied, "Deployment").Object, &d); err != nil {
		return nil, "", err
	}
	wait := ""
	if !rolledOut(&d) {
		wait = "starting"
	}
	return map[string]any{"host": mysqlName + "." + ns + ".svc.cluster.local", "port": fmt.Sprint(mysqlPort),
		"name": dbName(app), "user": string(cred["username"]), "secretName": mysqlName, "scheme": "mysql"}, wait, nil
}

// dropMySQL removes the server's Deployment and Service of ns, only the
// operator's own (a chart's of the name stays).
// ponytail: two reads per pass that mostly find nothing.
func (r *AppReconciler) dropMySQL(ctx context.Context, ns string) error {
	for _, o := range []client.Object{&corev1.Service{}, &appsv1.Deployment{}} {
		err := r.Get(ctx, client.ObjectKey{Namespace: ns, Name: mysqlName}, o)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if _, ours := o.GetLabels()[labelDatabase]; !ours || o.GetLabels()["app.kubernetes.io/managed-by"] != "cell-operator" {
			continue
		}
		if err := r.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

func mysqlWorkload(app *cellv1.App) []client.Object {
	db, e := app.Spec.Needs.Database, engineOf(app)
	size := db.Size
	if size.IsZero() {
		size = resource.MustParse("1Gi")
	}
	request, limit := resource.MustParse("256Mi"), resource.MustParse("1Gi")
	if db.Memory != nil {
		request, limit = *db.Memory, *db.Memory
	}
	m := meta(app, mysqlName)
	m.Labels[labelDatabase] = app.Name
	vm := *m.DeepCopy()
	vm.Annotations = map[string]string{annEngine: db.Engine}
	// No app label on the pods: the app's Service never selects them.
	pods := map[string]string{labelDatabase: app.Name}
	from := func(secret, key string) *corev1.EnvVarSource {
		return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: secret}, Key: key}}
	}
	port := intstr.FromInt32(mysqlPort)
	return []client.Object{
		&corev1.PersistentVolumeClaim{
			ObjectMeta: vm,
			Spec: corev1.PersistentVolumeClaimSpec{
				AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: size}},
			},
		},
		&appsv1.Deployment{
			ObjectMeta: m,
			Spec: appsv1.DeploymentSpec{
				Replicas: ptr(int32(1)),
				Selector: &metav1.LabelSelector{MatchLabels: pods},
				// The volume mounts on one pod at a time.
				Strategy: appsv1.DeploymentStrategy{Type: appsv1.RecreateDeploymentStrategyType},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: pods},
					Spec: corev1.PodSpec{EnableServiceLinks: ptr(false), Affinity: placement(app), Containers: append([]corev1.Container{{
						Name:  "database",
						Image: e.image,
						// Its own certificate, which the platform checks,
						// instead of one the server makes up at its start.
						// Without names a connection from 127.0.0.1 is never
						// localhost's, so the outside allow-list holds (E-429);
						// both images set it, the platform does not rely on that.
						Args: append(slices.Clone(e.args), "--skip-name-resolve", "--ssl-cert="+mysqlTLSPath+"/"+corev1.TLSCertKey, "--ssl-key="+mysqlTLSPath+"/"+corev1.TLSPrivateKeyKey),
						Env: append([]corev1.EnvVar{
							{Name: e.env + "ROOT_PASSWORD", ValueFrom: from(mysqlRoot, "rootPassword")},
							{Name: e.env + "DATABASE", Value: dbName(app)},
							{Name: e.env + "USER", ValueFrom: from(mysqlName, "username")},
							{Name: e.env + "PASSWORD", ValueFrom: from(mysqlName, "password")},
						}, e.upgrade...),
						Ports: []corev1.ContainerPort{{Name: "mysql", ContainerPort: mysqlPort}},
						// The image's first start runs a server without
						// network to set up: the port opens once it is done.
						ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Port: port}}, PeriodSeconds: 5},
						// A directory of the volume: the root of a fresh ext4
						// volume holds lost+found, and MySQL sets up only an
						// empty data directory.
						VolumeMounts: []corev1.VolumeMount{{Name: "data", MountPath: "/var/lib/mysql", SubPath: "data"}, tlsMount},
						// ponytail: one size for every app; a field in
						// needs.database when an app needs more.
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{corev1.ResourceMemory: request},
							Limits:   corev1.ResourceList{corev1.ResourceMemory: limit},
						},
					}}, outsideRelay()...), Volumes: []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{
						PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: mysqlName}}}, tlsVolume}},
				},
			},
		},
		&corev1.Service{
			ObjectMeta: m,
			Spec:       corev1.ServiceSpec{Selector: pods, Ports: []corev1.ServicePort{{Name: "mysql", Port: mysqlPort, TargetPort: port}}},
		},
	}
}

// outsideRelay is the relay of clients outside the cell (E-429): their
// connections reach the server from 127.0.0.1, where only their logins
// exist, and root and the app's login are refused. A connection runs one
// nc of busybox, the network gate's image; without it the outside port
// answers nothing.
func outsideRelay() []corev1.Container {
	if GateImage == "" {
		return nil
	}
	return []corev1.Container{{
		Name:      "outside",
		Image:     GateImage,
		Command:   []string{"nc", "-lk", "-p", fmt.Sprint(mysqlOutsidePort), "-e", "nc", "127.0.0.1", fmt.Sprint(mysqlPort)},
		Ports:     []corev1.ContainerPort{{Name: "outside", ContainerPort: mysqlOutsidePort}},
		Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("32Mi")}},
		// The internet may reach it: it needs no right at all.
		SecurityContext: &corev1.SecurityContext{RunAsNonRoot: ptr(true), RunAsUser: ptr(int64(65534)), AllowPrivilegeEscalation: ptr(false),
			Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}},
	}}
}

var (
	tlsVolume = corev1.Volume{Name: "cell-tls", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: mysqlTLS}}}
	tlsMount  = corev1.VolumeMount{Name: "cell-tls", MountPath: mysqlTLSPath, ReadOnly: true}
)

// serverCert makes a key and a certificate of its own for a database
// server known by hosts, valid for ten years (E-425). ponytail: never
// renewed; a cell that runs that long gets a new one with a restart.
func serverCert(hosts ...string) (crt, key string, err error) {
	k, err := rsa.GenerateKey(rand.Reader, 2048) // RSA: every client's TLS speaks it
	if err != nil {
		return "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return "", "", err
	}
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: hosts[0]}, DNSNames: hosts,
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(10, 0, 0), BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &k.PublicKey, k)
	if err != nil {
		return "", "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})), nil
}

// The dump and its load reach the server as root, with the password in an
// option file, never on the command line, and check its certificate. Both wait for the server: after
// a move it starts on a fresh volume, and a new pod's first connections are
// refused until the network policy admits it.
const (
	waitScript = `printf '[client]\npassword=%s\nssl-ca=%s\n%s\n' "$ROOT_PASSWORD" "$CA" "$VERIFY" > /tmp/my.cnf
i=0
until "$CLIENT" --defaults-extra-file=/tmp/my.cnf -h "$HOST" -u root -e 'SELECT 1' >/dev/null 2>/tmp/err; do
  i=$((i + 1)); [ "$i" -lt 120 ] || { cat /tmp/err; echo "the database does not answer"; exit 1; }
  sleep 5
done
`
	dumpScript = waitScript + `"$DUMPER" --defaults-extra-file=/tmp/my.cnf -h "$HOST" -u root --single-transaction --routines --triggers --events \
  --add-drop-database --databases "$DATABASE" > "$STAGE/dump.sql.part"
mv "$STAGE/dump.sql.part" "$STAGE/dump.sql"`
	// The app's user gets the password of the Secret, which a restore may
	// have put back (E-501): the dump holds no users.
	loadScript = waitScript + `printf "ALTER USER '%s'@'%%' IDENTIFIED BY '%s'" "$DB_USER" "$DB_PASSWORD" | "$CLIENT" --defaults-extra-file=/tmp/my.cnf -h "$HOST" -u root
"$CLIENT" --defaults-extra-file=/tmp/my.cnf -h "$HOST" -u root < "$STAGE/dump.sql"`
)

// withDump stages the app's MariaDB or MySQL in a backup or restore job: a
// backup dumps the app's database into /data/.database before restic runs,
// a restore lets restic fill it and loads the dump (it drops and makes the
// database again).
func withDump(job *batchv1.Job, app *cellv1.App, restore bool) {
	// Beside the database server, unless the app's volumes hold the job on
	// a machine (onNode wins): the dump then needs no traffic between
	// machines. The job's node affinity (the app's placement) stays.
	if spec := &job.Spec.Template.Spec; pinnedNode(spec) == "" {
		if spec.Affinity == nil {
			spec.Affinity = &corev1.Affinity{}
		}
		spec.Affinity.PodAffinity = &corev1.PodAffinity{RequiredDuringSchedulingIgnoredDuringExecution: []corev1.PodAffinityTerm{{
			LabelSelector: &metav1.LabelSelector{MatchLabels: map[string]string{labelDatabase: app.Name}}, TopologyKey: corev1.LabelHostname,
		}}}
	}
	e := engineOf(app)
	script := dumpScript
	if restore {
		script = loadScript
	}
	c := corev1.Container{
		Name:    "database",
		Image:   e.image,
		Command: []string{"sh", "-c", "set -eu\n" + script},
		Env: []corev1.EnvVar{
			{Name: "ROOT_PASSWORD", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: mysqlRoot}, Key: "rootPassword"}}},
			{Name: "HOST", Value: mysqlName}, {Name: "DATABASE", Value: dbName(app)},
			{Name: "DUMPER", Value: e.dump}, {Name: "CLIENT", Value: e.client}, {Name: "STAGE", Value: dumpStage},
			{Name: "CA", Value: mysqlTLSPath + "/" + corev1.TLSCertKey}, {Name: "VERIFY", Value: e.verify},
		},
		VolumeMounts: []corev1.VolumeMount{tlsMount},
	}
	if restore {
		from := func(key string) *corev1.EnvVarSource {
			return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: mysqlName}, Key: key}}
		}
		c.Env = append(c.Env, corev1.EnvVar{Name: "DB_USER", ValueFrom: from("username")}, corev1.EnvVar{Name: "DB_PASSWORD", ValueFrom: from("password")})
	}
	job.Spec.Template.Spec.Volumes = append(job.Spec.Template.Spec.Volumes, tlsVolume)
	stageIn(job, "dump", dumpStage, corev1.EnvVar{Name: "DUMP", Value: app.Spec.Needs.Database.Engine}, c, restore)
}

// stageIn adds a part of the app restic does not read itself to a backup or
// restore job, through an emptyDir at path: a backup runs c before restic,
// a restore after it. marker tells restic's script that the part is there.
func stageIn(job *batchv1.Job, volume, path string, marker corev1.EnvVar, c corev1.Container, restore bool) {
	spec := &job.Spec.Template.Spec
	spec.Volumes = append(spec.Volumes, corev1.Volume{Name: volume, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}})
	mount := corev1.VolumeMount{Name: volume, MountPath: path}
	c.VolumeMounts, c.Resources = append(c.VolumeMounts, mount), ownWork
	c.TerminationMessagePolicy = corev1.TerminationMessageFallbackToLogsOnError
	restic := &spec.Containers[0]
	if restore {
		// restic first, then the parts in parallel.
		if i := len(spec.InitContainers); i == 0 || spec.InitContainers[i-1].Name != "restic" && spec.InitContainers[i-1].Name != exportMain {
			spec.InitContainers = append(spec.InitContainers, spec.Containers[0])
			spec.Containers = nil
		}
		restic = &spec.InitContainers[len(spec.InitContainers)-1]
		spec.Containers = append(spec.Containers, c)
	} else {
		spec.InitContainers = append(spec.InitContainers, c)
	}
	restic.VolumeMounts = append(restic.VolumeMounts, mount)
	restic.Env = append(restic.Env, marker)
}

// lostMySQL tells whether a move lost the volume of the app's MariaDB or
// MySQL, known by its label (a chart's volume of the name is the chart's).
func lostMySQL(rs *cellv1.Restore, app *cellv1.App) bool {
	return app.MySQL() && slices.ContainsFunc(rs.Status.Lost, isMySQLClaim)
}

func isMySQLClaim(l cellv1.LostClaim) bool {
	_, ok := l.Labels[labelDatabase]
	return l.Name == mysqlName && ok
}
