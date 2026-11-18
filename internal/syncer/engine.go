package syncer

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"thynote/internal/media"
	"thynote/internal/notes"
	"thynote/internal/secrets"
)

const (
	defaultPort = 47824
	peerEvery   = 45 * time.Second
	driveEvery  = 15 * time.Second
	heardFor    = 40 * time.Second
	searchEvery = 10 * time.Minute
)

// Config is what the engine needs from the app.
type Config struct {
	DB       *sql.DB
	Notes    *notes.Service
	Media    *media.Store
	Secrets  secrets.Store
	DBPath   string
	Restored bool // the database was just restored from a backup

	OnStatus  func(Status)                               // something the Settings screen shows changed
	OnApplied func(notes []string, tasks, schedule bool) // data arrived from another computer

	// For tests.
	ListenAddr  string
	NoDiscovery bool
	Tick        time.Duration
}

// PeerStatus is one paired computer.
type PeerStatus struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Online   bool   `json:"online"`
	LastSync int64  `json:"lastSync"`
}

// DriveStatus is the USB drive or folder in use.
type DriveStatus struct {
	Path     string `json:"path"`
	Present  bool   `json:"present"`
	LastSync int64  `json:"lastSync"`
}

// PairInfo is what the user carries to the other computer.
type PairInfo struct {
	Code      string   `json:"code"`
	Addresses []string `json:"addresses"`
	ExpiresAt int64    `json:"expiresAt"`
}

// Status is everything Settings shows about sync.
type Status struct {
	Name    string       `json:"name"`
	Syncing bool         `json:"syncing"`
	Peers   []PeerStatus `json:"peers"`
	Drive   *DriveStatus `json:"drive"`
	Pairing *PairInfo    `json:"pairing"`
	Error   string       `json:"error"`
}

type heardPeer struct {
	addr string
	at   time.Time
}

// Engine runs sync in the background once this computer has something to
// sync with. Until then it listens on nothing and announces nothing.
type Engine struct {
	cfg Config
	st  *store

	mu       sync.Mutex
	id       *Identity
	active   bool
	port     int
	heardAt  map[string]heardPeer // paired computers seen on the network
	hosts    map[string]time.Time // computers showing a pairing code
	tried    map[string]time.Time
	online   map[string]bool
	pairing  *PairInfo
	failures int
	lastErr  string
	syncing  bool
	driveAt  time.Time
	searched time.Time

	session     sync.Mutex // one conversation at a time
	kick        chan struct{}
	announceNow chan struct{}
	instance    string

	ctx    context.Context
	cancel context.CancelFunc
	lis    net.Listener
	wg     sync.WaitGroup
}

// New prepares the engine; nothing runs until Start.
func New(ctx context.Context, cfg Config) (*Engine, error) {
	st, err := newStore(ctx, cfg.DB, cfg.Notes, cfg.Media)
	if err != nil {
		return nil, err
	}
	if cfg.Tick == 0 {
		cfg.Tick = 5 * time.Second
	}
	return &Engine{
		cfg: cfg, st: st,
		heardAt: map[string]heardPeer{}, hosts: map[string]time.Time{}, tried: map[string]time.Time{}, online: map[string]bool{},
		kick: make(chan struct{}, 1), announceNow: make(chan struct{}, 1), instance: randomHex(8),
	}, nil
}

// Start resumes sync if this computer is already set up for it.
func (e *Engine) Start(ctx context.Context) error {
	e.ctx, e.cancel = context.WithCancel(ctx)
	id, err := loadIdentity(e.cfg.Secrets, e.cfg.DBPath)
	if err != nil {
		return err
	}
	if id == nil {
		// A backup from another computer carries its list of peers, but not
		// the keys to talk to them: this computer starts unpaired.
		if _, err := e.cfg.DB.ExecContext(ctx, `DELETE FROM sync_peers`); err != nil {
			return err
		}
		if _, err := e.cfg.DB.ExecContext(ctx, `DELETE FROM sync_state WHERE key LIKE 'drive%'`); err != nil {
			return err
		}
	}
	if e.cfg.Restored || id == nil {
		if _, err := e.st.freshReplica(ctx); err != nil {
			return err
		}
	}
	if id == nil {
		return nil
	}
	e.mu.Lock()
	e.id = id
	e.mu.Unlock()
	e.st.self = id.ID
	peers, err := e.trusted(ctx)
	if err != nil {
		return err
	}
	drive, err := e.st.state(ctx, "drive_id")
	if err != nil {
		return err
	}
	if len(peers) > 0 || drive != "" {
		return e.activate()
	}
	return nil
}

// Stop ends all background work.
func (e *Engine) Stop() {
	if e.cancel == nil {
		return
	}
	e.cancel()
	e.mu.Lock()
	if e.lis != nil {
		e.lis.Close()
	}
	e.mu.Unlock()
	done := make(chan struct{})
	go func() { e.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
	}
}

// Kick asks for a sync soon: something changed here.
func (e *Engine) Kick() {
	select {
	case e.kick <- struct{}{}:
	default:
	}
}

// activate makes sure this computer has keys and is listening.
func (e *Engine) activate() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active {
		return nil
	}
	if e.id == nil {
		id, err := loadIdentity(e.cfg.Secrets, e.cfg.DBPath)
		if err != nil {
			return err
		}
		if id == nil {
			if id, err = createIdentity(e.cfg.Secrets, e.cfg.DBPath); err != nil {
				return err
			}
		}
		e.id = id
	}
	e.st.self = e.id.ID
	me := e.id.peerData()
	if _, err := e.cfg.DB.ExecContext(e.ctx,
		`INSERT INTO sync_peers (id, name, sign_key, box_key, added_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET name = excluded.name, revoked = 0`,
		me.ID, me.Name, me.Sign, me.Box, time.Now().UnixMilli()); err != nil {
		return err
	}
	lis, err := e.listen()
	if err != nil {
		return err
	}
	e.lis = lis
	e.port = lis.Addr().(*net.TCPAddr).Port
	e.active = true
	e.wg.Add(2)
	go e.accept(lis)
	go e.loop()
	if !e.cfg.NoDiscovery {
		e.discover(e.ctx)
	}
	return nil
}

func (e *Engine) listen() (net.Listener, error) {
	if e.cfg.ListenAddr != "" {
		return net.Listen("tcp4", e.cfg.ListenAddr)
	}
	lis, err := net.Listen("tcp4", ":"+strconv.Itoa(defaultPort))
	if err != nil {
		return net.Listen("tcp4", ":0") // something else has the usual port
	}
	return lis, nil
}

// trusted lists the computers this one syncs with.
func (e *Engine) trusted(ctx context.Context) ([]peerRow, error) {
	rows, err := e.cfg.DB.QueryContext(ctx,
		`SELECT id, name, sign_key, box_key, last_sync, last_addr FROM sync_peers WHERE revoked = 0 AND id != ? ORDER BY name`, e.st.self)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []peerRow
	for rows.Next() {
		var p peerRow
		if err := rows.Scan(&p.ID, &p.Name, &p.Sign, &p.Box, &p.lastSync, &p.lastAddr); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type peerRow struct {
	peerData
	lastSync int64
	lastAddr string
}

func (e *Engine) keys(ctx context.Context) (driveKeys, error) {
	peers, err := e.trusted(ctx)
	if err != nil {
		return driveKeys{}, err
	}
	k := driveKeys{me: e.id}
	for _, p := range peers {
		k.peers = append(k.peers, p.peerData)
	}
	return k, nil
}

// ---------- incoming connections ----------

func (e *Engine) accept(lis net.Listener) {
	defer e.wg.Done()
	for {
		c, err := lis.Accept()
		if err != nil {
			return
		}
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			defer c.Close()
			e.handle(c)
		}()
	}
}

func (e *Engine) handle(raw net.Conn) {
	cfg, err := e.id.tlsConfig([]string{protoSync, protoPair}, func(tls.ConnectionState) error { return nil })
	if err != nil {
		return
	}
	c := tls.Server(raw, cfg)
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if err := c.HandshakeContext(e.ctx); err != nil {
		return
	}
	cs := c.ConnectionState()
	if cs.NegotiatedProtocol == protoPair {
		e.handlePair(c)
		return
	}
	pub, err := presented(cs)
	if err != nil {
		return
	}
	peers, err := e.trusted(e.ctx)
	if err != nil {
		return
	}
	i := slices.IndexFunc(peers, func(p peerRow) bool { return p.Sign == base64.StdEncoding.EncodeToString(pub) })
	if i < 0 {
		return // not one of this user's computers
	}
	if !e.session.TryLock() {
		return // busy; the other side tries again shortly
	}
	defer e.session.Unlock()
	e.talk(c, peers[i], false)
}

func (e *Engine) handlePair(c *tls.Conn) {
	e.mu.Lock()
	p := e.pairing
	e.mu.Unlock()
	if p == nil || time.Now().UnixMilli() > p.ExpiresAt {
		return
	}
	device, err := answerPair(c, e.id, p.Code)
	if errors.Is(err, ErrBadCode) {
		e.mu.Lock()
		e.failures++
		if e.failures >= pairAttempts {
			e.pairing = nil // someone may be guessing: this code is finished
			e.lastErr = "Too many wrong codes. Start again to get a new one."
		}
		e.mu.Unlock()
		e.notify()
		return
	}
	if err != nil {
		return
	}
	if err := e.addPeer(device); err != nil {
		return
	}
	e.mu.Lock()
	e.pairing = nil
	e.lastErr = ""
	e.mu.Unlock()
	e.notify()
	e.Kick()
}

func (e *Engine) addPeer(d peerData) error {
	_, err := e.cfg.DB.ExecContext(e.ctx,
		`INSERT INTO sync_peers (id, name, sign_key, box_key, added_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET name = excluded.name, sign_key = excluded.sign_key, box_key = excluded.box_key, revoked = 0`,
		d.ID, d.Name, d.Sign, d.Box, time.Now().UnixMilli())
	return err
}

// talk runs one conversation with a computer already known to be trusted.
func (e *Engine) talk(c net.Conn, p peerRow, dialled bool) error {
	e.setSyncing(true)
	defer e.setSyncing(false)
	stats, err := exchange(e.ctx, c, e.st, dialled)
	e.mu.Lock()
	e.online[p.ID] = err == nil || e.online[p.ID]
	if err != nil && errors.Is(err, ErrVersion) {
		e.lastErr = ErrVersion.Error()
	} else if err == nil {
		e.lastErr = ""
	}
	port := e.heardAt[p.ID]
	e.mu.Unlock()
	if err != nil {
		return err
	}
	addr := port.addr
	if addr == "" && dialled {
		addr = c.RemoteAddr().String()
	}
	e.cfg.DB.ExecContext(e.ctx, `UPDATE sync_peers SET last_sync = ?, last_addr = CASE WHEN ? != '' THEN ? ELSE last_addr END WHERE id = ?`,
		time.Now().UnixMilli(), addr, addr, p.ID)
	e.afterApply(stats)
	return nil
}

func (e *Engine) afterApply(stats Stats) {
	st := e.st
	changed, tasks, schedule := st.changedNotes, st.changedTasks, st.changedSchedule
	st.changedNotes, st.changedTasks, st.changedSchedule = nil, false, false
	if (len(changed) > 0 || tasks || schedule) && e.cfg.OnApplied != nil {
		e.cfg.OnApplied(changed, tasks, schedule)
	}
	if st.removed {
		st.removed = false
		// Another of the user's computers removed this one.
		e.cfg.DB.ExecContext(e.ctx, `DELETE FROM sync_peers WHERE id != ?`, st.self)
		e.mu.Lock()
		e.online = map[string]bool{}
		e.mu.Unlock()
	}
	if stats.Applied > 0 {
		e.Kick() // others may want what just arrived
	}
	e.notify()
}

func (e *Engine) setSyncing(on bool) {
	e.mu.Lock()
	e.syncing = on
	e.mu.Unlock()
	e.notify()
}

// ---------- the background loop ----------

func (e *Engine) loop() {
	defer e.wg.Done()
	tick := time.NewTicker(e.cfg.Tick)
	defer tick.Stop()
	var soon <-chan time.Time
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-e.kick:
			if soon == nil {
				soon = time.After(min(2*time.Second, e.cfg.Tick)) // a burst of edits becomes one sync
			}
		case <-soon:
			soon = nil
			e.sweep(true)
		case <-tick.C:
			e.sweep(false)
		}
	}
}

// sweep syncs with every computer and drive that's reachable and due.
func (e *Engine) sweep(force bool) {
	peers, err := e.trusted(e.ctx)
	if err != nil {
		return
	}
	now := time.Now()
	for _, p := range peers {
		e.mu.Lock()
		h := e.heardAt[p.ID]
		fresh := now.Sub(h.at) < heardFor
		due := force || now.Sub(e.tried[p.ID]) >= peerEvery || (fresh && !e.online[p.ID])
		addr := p.lastAddr
		if fresh {
			addr = h.addr
		}
		if due && addr != "" {
			e.tried[p.ID] = now
		}
		e.mu.Unlock()
		if !due || addr == "" {
			continue
		}
		if err := e.syncPeer(p, addr); err != nil {
			e.mu.Lock()
			changed := e.online[p.ID]
			e.online[p.ID] = false
			e.mu.Unlock()
			if changed {
				e.notify()
			}
		}
	}
	e.searchNearby(peers)
	e.sweepDrive(force)
}

func (e *Engine) syncPeer(p peerRow, addr string) error {
	want, err := base64.StdEncoding.DecodeString(p.Sign)
	if err != nil {
		return err
	}
	cfg, err := e.id.tlsConfig([]string{protoSync}, func(cs tls.ConnectionState) error {
		pub, err := presented(cs)
		if err != nil {
			return err
		}
		if !pub.Equal(ed25519.PublicKey(want)) {
			return errors.New("that isn't the computer it claims to be")
		}
		return nil
	})
	if err != nil {
		return err
	}
	dial := tls.Dialer{NetDialer: &net.Dialer{Timeout: 3 * time.Second}, Config: cfg}
	ctx, cancel := context.WithTimeout(e.ctx, 8*time.Second)
	defer cancel()
	c, err := dial.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer c.Close()
	if !e.session.TryLock() {
		return nil
	}
	defer e.session.Unlock()
	return e.talk(c, p, true)
}

func (e *Engine) sweepDrive(force bool) {
	id, _ := e.st.state(e.ctx, "drive_id")
	last, _ := e.st.state(e.ctx, "drive_path")
	if id == "" {
		e.adoptDrive()
		return
	}
	e.mu.Lock()
	due := force || time.Since(e.driveAt) >= driveEvery
	if due {
		e.driveAt = time.Now()
	}
	e.mu.Unlock()
	if !due {
		return
	}
	root := findDrive(id, last)
	if root == "" {
		e.notify()
		return
	}
	if root != last {
		e.st.setState(e.ctx, "drive_path", root)
	}
	e.runDrive(root)
}

// adoptDrive starts using a drive another paired computer already set up.
func (e *Engine) adoptDrive() {
	peers, err := e.trusted(e.ctx)
	if err != nil || len(peers) == 0 {
		return
	}
	for _, root := range driveRoots() {
		id := ""
		if statQuick(driveMarker(root)) {
			id = readDriveID(root)
		}
		if id == "" {
			continue
		}
		for _, p := range peers {
			if statQuick(root + "/" + driveDir + "/devices/" + p.ID + ".bundle") {
				e.st.setState(e.ctx, "drive_id", id)
				e.st.setState(e.ctx, "drive_path", root)
				e.runDrive(root)
				return
			}
		}
	}
}

func (e *Engine) runDrive(root string) error {
	if !e.session.TryLock() {
		return nil
	}
	defer e.session.Unlock()
	k, err := e.keys(e.ctx)
	if err != nil {
		return err
	}
	e.setSyncing(true)
	defer e.setSyncing(false)
	stats, err := syncDrive(e.ctx, root, e.st, k)
	e.mu.Lock()
	if err != nil {
		e.lastErr = "Couldn't use the drive: " + err.Error()
	} else {
		e.lastErr = ""
	}
	e.mu.Unlock()
	if err == nil {
		e.st.setState(e.ctx, "drive_sync", strconv.FormatInt(time.Now().UnixMilli(), 10))
	}
	e.afterApply(stats)
	return err
}

// ---------- discovery ----------

func (e *Engine) makeBeacon() beacon {
	nonce := randomHex(8)
	b := beacon{Version: protocolVersion, Instance: e.instance, Nonce: nonce}
	e.mu.Lock()
	b.Port = e.port
	b.Pairing = e.pairing != nil
	e.mu.Unlock()
	peers, err := e.trusted(e.ctx)
	if err != nil {
		return b
	}
	for _, p := range peers {
		if s := pairSecret(e.id.Box, p.Box); s != nil {
			b.Tags = append(b.Tags, beaconTag(s, nonce))
		}
	}
	return b
}

func (e *Engine) heard(b beacon, ip net.IP) {
	if b.Version != protocolVersion || b.Instance == e.instance || b.Port <= 0 {
		return
	}
	addr := net.JoinHostPort(ip.String(), strconv.Itoa(b.Port))
	e.mu.Lock()
	if b.Pairing {
		e.hosts[addr] = time.Now()
	} else {
		delete(e.hosts, addr)
	}
	e.mu.Unlock()
	if len(b.Tags) == 0 {
		return
	}
	peers, err := e.trusted(e.ctx)
	if err != nil {
		return
	}
	for _, p := range peers {
		s := pairSecret(e.id.Box, p.Box)
		if s != nil && slices.Contains(b.Tags, beaconTag(s, b.Nonce)) {
			e.mu.Lock()
			first := time.Since(e.heardAt[p.ID].at) >= heardFor
			e.heardAt[p.ID] = heardPeer{addr: addr, at: time.Now()}
			e.mu.Unlock()
			if first {
				e.Kick()
			}
			return
		}
	}
}

// ---------- what Settings asks for ----------

// StartPairing shows a code for another computer to type.
func (e *Engine) StartPairing() (PairInfo, error) {
	if err := e.activate(); err != nil {
		return PairInfo{}, err
	}
	code, err := newCode()
	if err != nil {
		return PairInfo{}, err
	}
	e.mu.Lock()
	info := PairInfo{Code: code, ExpiresAt: time.Now().Add(pairLifetime).UnixMilli()}
	host := localAddresses()
	if e.cfg.ListenAddr != "" {
		host = []string{"127.0.0.1"}
	}
	for _, ip := range host {
		info.Addresses = append(info.Addresses, net.JoinHostPort(ip, strconv.Itoa(e.port)))
	}
	e.pairing, e.failures, e.lastErr = &info, 0, ""
	e.mu.Unlock()
	select {
	case e.announceNow <- struct{}{}:
	default:
	}
	e.notify()
	return info, nil
}

// CancelPairing withdraws the code.
func (e *Engine) CancelPairing() {
	e.mu.Lock()
	e.pairing = nil
	e.mu.Unlock()
	e.notify()
}

// Join pairs with the computer showing this code. address is optional: on
// most networks the computer is found by itself.
func (e *Engine) Join(ctx context.Context, code, address string) (string, error) {
	if len(normalCode(code)) != 10 {
		return "", errors.New("the code has 10 characters")
	}
	if err := e.activate(); err != nil {
		return "", err
	}
	targets, err := e.joinTargets(ctx, address)
	if err != nil {
		return "", err
	}
	last := errors.New("couldn't find the other computer. Check it's showing a code, or type its address too")
	for _, addr := range targets {
		device, err := joinPair(ctx, addr, e.id, code)
		if err != nil {
			last = err
			if !errors.Is(err, ErrBadCode) {
				last = fmt.Errorf("couldn't reach the other computer at %s. Its firewall may be blocking thynote", addr)
			}
			continue
		}
		if err := e.addPeer(device); err != nil {
			return "", err
		}
		e.cfg.DB.ExecContext(ctx, `UPDATE sync_peers SET last_addr = ? WHERE id = ?`, addr, device.ID)
		e.Kick()
		e.notify()
		return device.Name, nil
	}
	return "", last
}

func (e *Engine) joinTargets(ctx context.Context, address string) ([]string, error) {
	if a := strings.TrimSpace(address); a != "" {
		if _, _, err := net.SplitHostPort(a); err != nil {
			a = net.JoinHostPort(a, strconv.Itoa(defaultPort))
		}
		return []string{a}, nil
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		e.mu.Lock()
		var out []string
		for addr, at := range e.hosts {
			if time.Since(at) < heardFor {
				out = append(out, addr)
			}
		}
		e.mu.Unlock()
		if len(out) > 0 {
			return out, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	if e.cfg.NoDiscovery {
		return nil, nil
	}
	return probe(ctx, nearbyHosts(e.port != defaultPort), defaultPort), nil // this network drops announcements
}

// searchNearby looks for paired computers that have gone quiet, in case the
// network drops announcements and one of them changed address.
func (e *Engine) searchNearby(peers []peerRow) {
	e.mu.Lock()
	var quiet []peerRow
	for _, p := range peers {
		if !e.online[p.ID] && time.Since(e.heardAt[p.ID].at) >= heardFor {
			quiet = append(quiet, p)
		}
	}
	due := len(quiet) > 0 && !e.cfg.NoDiscovery && time.Since(e.searched) >= searchEvery
	if due {
		e.searched = time.Now()
	}
	e.mu.Unlock()
	if !due {
		return
	}
	found := probe(e.ctx, nearbyHosts(e.port != defaultPort), defaultPort)
	for _, p := range quiet {
		for _, addr := range found {
			if e.syncPeer(p, addr) == nil {
				break
			}
		}
	}
}

// RemovePeer stops trusting a computer. Its notes stay where they are; it
// just can't sync with this one, or read anything left on a drive, again.
func (e *Engine) RemovePeer(ctx context.Context, id string) error {
	if _, err := e.cfg.DB.ExecContext(ctx, `UPDATE sync_peers SET revoked = 1 WHERE id = ?`, id); err != nil {
		return err
	}
	e.Kick()
	e.notify()
	return nil
}

// SyncNow syncs with everything reachable.
func (e *Engine) SyncNow() {
	e.mu.Lock()
	active := e.active
	e.mu.Unlock()
	if active {
		go e.sweep(true)
	}
}

// UseDrive starts syncing through a USB drive or folder.
func (e *Engine) UseDrive(ctx context.Context, root string) error {
	if err := e.activate(); err != nil {
		return err
	}
	id, err := prepareDrive(root)
	if err != nil {
		return err
	}
	if err := e.st.setState(ctx, "drive_id", id); err != nil {
		return err
	}
	if err := e.st.setState(ctx, "drive_path", root); err != nil {
		return err
	}
	go e.runDrive(root)
	e.notify()
	return nil
}

// ForgetDrive stops using the drive; what's on it stays there.
func (e *Engine) ForgetDrive(ctx context.Context) error {
	_, err := e.cfg.DB.ExecContext(ctx, `DELETE FROM sync_state WHERE key LIKE 'drive%'`)
	e.notify()
	return err
}

// Status reports the current state.
func (e *Engine) Status(ctx context.Context) Status {
	var s Status
	if e.st.self != "" {
		peers, _ := e.trusted(ctx)
		e.mu.Lock()
		for _, p := range peers {
			s.Peers = append(s.Peers, PeerStatus{ID: p.ID, Name: p.Name, Online: e.online[p.ID], LastSync: p.lastSync})
		}
		e.mu.Unlock()
	}
	e.mu.Lock()
	if e.id != nil {
		s.Name = e.id.Name
	}
	s.Syncing, s.Pairing, s.Error = e.syncing, e.pairing, e.lastErr
	e.mu.Unlock()
	if id, _ := e.st.state(ctx, "drive_id"); id != "" {
		last, _ := e.st.state(ctx, "drive_path")
		at, _ := e.st.state(ctx, "drive_sync")
		n, _ := strconv.ParseInt(at, 10, 64)
		root := findDrive(id, last)
		s.Drive = &DriveStatus{Path: last, Present: root != "", LastSync: n}
	}
	return s
}

func (e *Engine) notify() {
	if e.cfg.OnStatus != nil && e.ctx != nil && e.ctx.Err() == nil {
		go e.cfg.OnStatus(e.Status(e.ctx))
	}
}
