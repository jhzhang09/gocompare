package native

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/config"
	"gocompare/internal/i18n"
	"gocompare/internal/remote"
)

const listTimeout = 30 * time.Second

type remoteProtocol struct {
	scheme string
	key    string
}

var remoteProtocols = []remoteProtocol{
	{"sftp", "remote.proto.sftp"},
	{"smb", "remote.proto.smb"},
	{"ftp", "remote.proto.ftp"},
	{"ftps", "remote.proto.ftps"},
	{"webdav", "remote.proto.webdav"},
	{"webdav+https", "remote.proto.webdavs"},
}

type remoteDialog struct {
	side    int
	opened  bool
	browse  bool
	pickDir bool

	protocol   string
	host       string
	port       string
	user       string
	domain     string
	share      string
	password   string
	identity   string
	passphrase string

	sshHosts  []remote.SSHHost
	sshChoice string
	recents   []config.RemoteBookmark

	ep       remote.Endpoint
	dir      string
	dirFor   string
	entries  []remote.Entry
	selected string
	manual   string
	noList   bool

	loading bool
	err     string
	gen     uint64
	cancel  context.CancelFunc

	// MyGo 1.0 signals
	sigsReady     bool
	rev           *ui.Signal[uint64]
	openedSig     *ui.Signal[bool]
	protoSig      *ui.Signal[string]
	sshChoiceSig  *ui.Signal[string]
	hostSig       *ui.Signal[string]
	portSig       *ui.Signal[string]
	userSig       *ui.Signal[string]
	domainSig     *ui.Signal[string]
	shareSig      *ui.Signal[string]
	passSig       *ui.Signal[string]
	identitySig   *ui.Signal[string]
	passphraseSig *ui.Signal[string]
	manualSig     *ui.Signal[string]
}

func (d *remoteDialog) ensureSignals() {
	if d.sigsReady {
		return
	}
	d.sigsReady = true
	d.rev = ui.NewSignal[uint64](1)
	d.openedSig = ui.NewSignal(d.opened)
	d.protoSig = ui.NewSignal(d.protocol)
	if d.sshChoice == "" {
		d.sshChoice = i18n.T("remote.sshConfigNone")
	}
	d.sshChoiceSig = ui.NewSignal(d.sshChoice)
	d.hostSig = ui.NewSignal(d.host)
	d.portSig = ui.NewSignal(d.port)
	d.userSig = ui.NewSignal(d.user)
	d.domainSig = ui.NewSignal(d.domain)
	d.shareSig = ui.NewSignal(d.share)
	d.passSig = ui.NewSignal(d.password)
	d.identitySig = ui.NewSignal(d.identity)
	d.passphraseSig = ui.NewSignal(d.passphrase)
	d.manualSig = ui.NewSignal(d.manual)
}

func (d *remoteDialog) sync() {
	if !d.sigsReady {
		return
	}
	d.openedSig.Set(d.opened)
	d.protoSig.Set(d.protocol)
	d.sshChoiceSig.Set(d.sshChoice)
	d.hostSig.Set(d.host)
	d.portSig.Set(d.port)
	d.userSig.Set(d.user)
	d.domainSig.Set(d.domain)
	d.shareSig.Set(d.share)
	d.passSig.Set(d.password)
	d.identitySig.Set(d.identity)
	d.passphraseSig.Set(d.passphrase)
	d.manualSig.Set(d.manual)
	d.rev.Set(d.rev.Peek() + 1)
}

func protocolLabels() []string {
	labels := make([]string, len(remoteProtocols))
	for i, p := range remoteProtocols {
		labels[i] = i18n.T(p.key)
	}
	return labels
}

func (d *remoteDialog) scheme() string {
	for _, p := range remoteProtocols {
		if i18n.T(p.key) == d.protocol {
			return p.scheme
		}
	}
	return "sftp"
}

func (d *remoteDialog) setScheme(scheme string) {
	for _, p := range remoteProtocols {
		if p.scheme == scheme {
			d.protocol = i18n.T(p.key)
		}
	}
}

func (a *workspaceState) openRemoteDialog(side int) {
	if a.busy {
		return
	}
	d := &remoteDialog{side: side, opened: true, pickDir: a.kind == kindDirectory}
	d.setScheme("sftp")
	d.sshHosts, _ = remote.LoadSSHConfig("")
	if a.remotesFile != "" {
		d.recents = config.LoadRemotes(a.remotesFile)
	}
	if raw := a.paths[side]; remote.IsURL(raw) {
		d.fillFromURL(raw, d.pickDir)
	} else if len(d.recents) > 0 {
		d.fillFromBookmark(d.recents[0])
	}
	a.remoteDialog = d
	a.bump()
}

func (d *remoteDialog) fillFromBookmark(b config.RemoteBookmark) {
	d.setScheme(b.Scheme)
	d.host, d.port, d.user, d.domain, d.share, d.identity = b.Host, b.Port, b.User, b.Domain, b.Share, b.IdentityFile
	d.dir = b.Dir
	d.dirFor = d.endpoint().Key()
	d.password, d.passphrase = "", ""
	d.err = ""
	d.sync()
}

func (d *remoteDialog) fillFromURL(raw string, isDir bool) {
	parse := remote.ParseURL
	if isDir {
		parse = remote.ParseDirURL
	}
	store, p, err := parse(raw)
	if err != nil {
		return
	}
	ep, ok := endpointOf(raw, store)
	if !ok {
		return
	}
	d.setScheme(ep.Scheme)
	d.host, d.port, d.user, d.domain, d.share = ep.Host, ep.Port, ep.User, ep.Domain, ep.Share
	d.dir = p
	if !isDir {
		d.dir = parentDir(ep.Scheme, p)
	}
	d.dirFor = d.endpoint().Key()
}

func endpointOf(raw string, store remote.Store) (remote.Endpoint, bool) {
	scheme, _, _ := strings.Cut(raw, "://")
	ep := remote.Endpoint{Scheme: strings.ToLower(scheme)}
	var addr string
	switch st := store.(type) {
	case *remote.SFTP:
		addr, ep.User = st.Addr, st.User
	case *remote.SMB:
		addr, ep.User, ep.Domain, ep.Share = st.Addr, st.User, st.Domain, st.Share
	case *remote.FTP:
		addr, ep.User = st.Addr, st.User
	case *remote.WebDAV:
		addr = strings.TrimPrefix(strings.TrimPrefix(st.Base, "https://"), "http://")
		ep.User = st.User
	default:
		return ep, false
	}
	host, port, err := splitHostPort(addr)
	if err != nil {
		return ep, false
	}
	ep.Host, ep.Port = host, port
	if ep.Port == remote.DefaultPort(ep.Scheme) {
		ep.Port = ""
	}
	return ep, true
}

func splitHostPort(addr string) (string, string, error) {
	if !strings.Contains(addr, ":") || strings.HasSuffix(addr, "]") {
		return strings.Trim(addr, "[]"), "", nil
	}
	i := strings.LastIndex(addr, ":")
	return strings.Trim(addr[:i], "[]"), addr[i+1:], nil
}

func (d *remoteDialog) endpoint() remote.Endpoint {
	ep := remote.Endpoint{Scheme: d.scheme(), Host: strings.TrimSpace(d.host), Port: strings.TrimSpace(d.port), User: strings.TrimSpace(d.user)}
	if ep.Scheme == "smb" {
		ep.Domain = strings.TrimSpace(d.domain)
		ep.Share = strings.Trim(strings.TrimSpace(d.share), `/\`)
	}
	return ep
}

func (a *workspaceState) remoteConnect() {
	d := a.remoteDialog
	if d == nil || d.loading {
		return
	}
	ep := d.endpoint()
	if ep.Host == "" {
		d.err = i18n.T("remote.errHost")
		d.sync()
		return
	}
	d.ep = ep
	if d.password != "" {
		if a.remoteSecrets == nil {
			a.remoteSecrets = map[string]string{}
		}
		a.remoteSecrets[ep.Key()] = d.password
	}
	if a.remoteIdentities == nil {
		a.remoteIdentities = map[string]string{}
	}
	if a.remotePassphrases == nil {
		a.remotePassphrases = map[string]string{}
	}
	if id := strings.TrimSpace(d.identity); id != "" && ep.Scheme == "sftp" {
		a.remoteIdentities[ep.Key()] = id
	} else {
		delete(a.remoteIdentities, ep.Key())
	}
	if d.passphrase != "" && ep.Scheme == "sftp" {
		a.remotePassphrases[ep.Key()] = d.passphrase
	} else {
		delete(a.remotePassphrases, ep.Key())
	}
	start := d.dir
	if d.dirFor != ep.Key() {
		start = ""
	}
	a.remoteList(start)
}

func (a *workspaceState) remoteList(dir string) {
	d := a.remoteDialog
	if d == nil {
		return
	}
	raw := d.ep.URL("")
	store, err := remote.ParseBrowseURL(raw)
	if err != nil {
		d.err = err.Error()
		d.sync()
		return
	}
	key := d.ep.Key()
	auth := remoteAuth{
		passwords:   map[string]string{key: a.remoteSecrets[key]},
		identities:  map[string]string{key: a.remoteIdentities[key]},
		passphrases: map[string]string{key: a.remotePassphrases[key]},
	}
	auth.apply(raw, store)
	lister, ok := store.(remote.Lister)
	if !ok {
		d.browse, d.noList = true, true
		d.sync()
		return
	}
	if d.cancel != nil {
		d.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	d.cancel = cancel
	d.gen++
	gen := d.gen
	d.loading, d.err = true, ""
	d.sync()
	run := func() {
		defer cancel()
		resolved, entries, err := lister.List(ctx, dir)
		a.publish(func() {
			if a.remoteDialog != d || d.gen != gen {
				return
			}
			d.loading = false
			if err != nil {
				a.remoteListFailed(d, dir, err)
				d.sync()
				return
			}
			d.browse, d.noList = true, false
			d.dir, d.entries, d.selected = resolved, entries, ""
			d.sync()
		})
	}
	if a.win == nil {
		run()
	} else {
		go run()
	}
}

func (a *workspaceState) remoteListFailed(d *remoteDialog, dir string, err error) {
	if !d.browse && dir != "" && errors.Is(err, fs.ErrNotExist) {
		a.remoteList("")
		return
	}
	var hostKey *remote.HostKeyError
	switch {
	case errors.As(err, &hostKey):
		a.hostKeyPrompt = &hostKeyPrompt{err: hostKey, retry: func() { a.remoteList(dir) }, opened: true, openedSig: ui.NewSignal(true)}
	case errors.Is(err, remote.ErrListUnsupported):
		d.browse, d.noList = true, true
		d.manual = dir
	case errors.Is(err, remote.ErrAuth) && d.ep.Scheme == "sftp" && d.password == "":
		d.browse = false
		d.err = i18n.T("remote.errSSHAuth")
	default:
		d.browse = false
		d.err = friendlyRemoteError(err)
	}
}

func (a *workspaceState) closeRemoteDialog() {
	if d := a.remoteDialog; d != nil && d.cancel != nil {
		d.cancel()
	}
	a.remoteDialog = nil
	a.bump()
}

func (a *workspaceState) remoteChoose() {
	d := a.remoteDialog
	if d == nil {
		return
	}
	p := d.selected
	if d.pickDir {
		p = d.dir
	}
	if d.noList {
		p = strings.TrimSpace(d.manual)
	}
	if !d.canChoose() {
		return
	}
	a.paths[d.side] = d.ep.URL(p)
	dir := p
	if !d.pickDir {
		dir = parentDir(d.ep.Scheme, p)
	}
	if a.remotesFile != "" {
		_, _ = config.AddRemote(a.remotesFile, config.RemoteBookmark{
			Scheme: d.ep.Scheme, Host: d.ep.Host, Port: d.ep.Port, User: d.ep.User, Domain: d.ep.Domain, Share: d.ep.Share,
			Dir: dir, IdentityFile: a.remoteIdentities[d.ep.Key()],
		})
	}
	a.closeRemoteDialog()
	a.sync()
	if strings.TrimSpace(a.paths[1-d.side]) != "" {
		a.guard(a.load)
	}
}

func child(scheme, dir, name string) string {
	p := path.Join(dir, name)
	if scheme == "ftp" || scheme == "ftps" || scheme == "smb" {
		return strings.TrimLeft(p, "/")
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func parentDir(scheme, p string) string {
	parent := path.Dir(strings.TrimRight(p, "/"))
	if parent == "." {
		parent = ""
	}
	if parent == "" && scheme != "ftp" && scheme != "ftps" && scheme != "smb" {
		parent = "/"
	}
	return parent
}

func (d *remoteDialog) crumbs() ([]string, []func(a *workspaceState)) {
	parts := strings.FieldsFunc(d.dir, func(r rune) bool { return r == '/' })
	var items []string
	var jumps []func(a *workspaceState)
	scheme := d.ep.Scheme
	switch scheme {
	case "smb":
		items = append(items, d.ep.Host)
		jumps = append(jumps, func(a *workspaceState) { d.ep.Share = ""; a.remoteList("") })
		if d.ep.Share != "" {
			items = append(items, d.ep.Share)
			jumps = append(jumps, func(a *workspaceState) { a.remoteList("") })
		}
	case "ftp", "ftps":
		items = append(items, "~")
		jumps = append(jumps, func(a *workspaceState) { a.remoteList("") })
	default:
		items = append(items, "/")
		jumps = append(jumps, func(a *workspaceState) { a.remoteList("/") })
	}
	for i, part := range parts {
		target := strings.Join(parts[:i+1], "/")
		if scheme != "smb" && scheme != "ftp" && scheme != "ftps" {
			target = "/" + target
		}
		items = append(items, part)
		jumps = append(jumps, func(a *workspaceState) { a.remoteList(target) })
	}
	return items, jumps
}

func (d *remoteDialog) canChoose() bool {
	switch {
	case d.loading:
		return false
	case d.noList:
		return strings.TrimSpace(d.manual) != ""
	case d.pickDir:
		return d.browse && !(d.ep.Scheme == "smb" && d.ep.Share == "")
	}
	return d.selected != ""
}

func (a *workspaceState) remoteOpenEntry(e remote.Entry) {
	d := a.remoteDialog
	if d == nil || d.loading {
		return
	}
	if d.ep.Scheme == "smb" && d.ep.Share == "" {
		d.ep.Share = e.Name
		a.remoteList("")
		return
	}
	p := child(d.ep.Scheme, d.dir, e.Name)
	if e.Dir {
		a.remoteList(p)
		return
	}
	if !d.pickDir {
		d.selected = p
		d.sync()
	}
}

func (a *workspaceState) remoteUp() {
	d := a.remoteDialog
	if d == nil {
		return
	}
	if d.ep.Scheme == "smb" && d.dir == "" {
		d.ep.Share = ""
		a.remoteList("")
		return
	}
	a.remoteList(parentDir(d.ep.Scheme, d.dir))
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func (a *workspaceState) remoteDialogView() {
	ui.DynamicOn(func() *remoteDialog { _ = a.rev.Get(); return a.remoteDialog }, func(d *remoteDialog) {
		if d == nil {
			return
		}
		d.ensureSignals()
		watchChanges(d.openedSig, func(open bool) {
			d.opened = open
			if !open && a.remoteDialog == d {
				a.closeRemoteDialog()
			}
		})
		watchChanges(d.protoSig, func(v string) {
			d.protocol = v
			d.port, d.err = "", ""
			d.sync()
		})
		watchChanges(d.sshChoiceSig, func(v string) {
			d.sshChoice = v
			for _, h := range d.sshHosts {
				if h.Alias == v {
					d.host, d.port, d.user, d.identity = h.HostName, h.Port, h.User, h.IdentityFile
					d.sync()
					break
				}
			}
		})
		watchChanges(d.hostSig, func(v string) { d.host = v; d.rev.Set(d.rev.Peek() + 1) })
		watchChanges(d.portSig, func(v string) { d.port = v })
		watchChanges(d.userSig, func(v string) { d.user = v })
		watchChanges(d.domainSig, func(v string) { d.domain = v })
		watchChanges(d.shareSig, func(v string) { d.share = v })
		watchChanges(d.passSig, func(v string) { d.password = v })
		watchChanges(d.identitySig, func(v string) { d.identity = v })
		watchChanges(d.passphraseSig, func(v string) { d.passphrase = v })
		watchChanges(d.manualSig, func(v string) { d.manual = v; d.rev.Set(d.rev.Peek() + 1) })

		titles := []string{"remote.dialogTitleLeft", "remote.dialogTitleRight"}
		if d.pickDir {
			titles = []string{"remote.dirTitleLeft", "remote.dirTitleRight"}
		}
		ui.Dialog(d.openedSig, func(panel ui.Element) {
			panel.Label(i18n.T(titles[d.side])).Style(s.Width(620), s.Padding(18, 20), s.Radius(12))
			ui.DynamicOn(func() bool { _ = d.rev.Get(); return d.browse }, func(browse bool) {
				card := ui.Column().Style(s.Width(s.Fill), s.Gap(12))
				if browse {
					card.Style(s.Height(520))
				}
				card.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(iconFolderOpen).Style(s.Size(16, 16), s.TextColor(palTokens.baseAccent))
						ui.Text(i18n.T(titles[d.side])).Style(s.FontSize(15), s.FontWeight(s.Bold))
						ui.Box().Style(s.Grow(1))
						iconCloseBtn(i18n.T("dialog.cancel"), a.closeRemoteDialog)
					})
					if browse {
						a.remoteBrowseView(d)
					} else {
						a.remoteFormView(d)
					}
				})
			})
		})
	})
}

func (a *workspaceState) remoteFormView(d *remoteDialog) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		if len(d.recents) > 0 {
			ui.Text(i18n.T("remote.recent")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(palTokens.sidebarText))
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
				for _, b := range d.recents {
					b := b
					label := b.Scheme + "  " + bookmarkTitle(b)
					compactBtn(label, nil, btnSecondary, false).OnClick(func() {
						d.fillFromBookmark(b)
						a.remoteConnect()
					})
				}
			})
			ui.Box().Style(styleDividerH)
		}
		formRow(i18n.T("remote.protocol"), func() {
			simpleSelect(d.protoSig, protocolLabels(), false).Style(s.Grow(1))
		})
		ui.DynamicOn(func() string { _ = d.rev.Get(); return d.scheme() }, func(scheme string) {
			if scheme == "sftp" && len(d.sshHosts) > 0 {
				formRow(i18n.T("remote.sshConfig"), func() {
					options := []string{i18n.T("remote.sshConfigNone")}
					for _, h := range d.sshHosts {
						options = append(options, h.Alias)
					}
					simpleSelect(d.sshChoiceSig, options, false).Style(s.Grow(1))
				})
			}
			formRow(i18n.T("remote.host"), func() {
				ui.TextInput(d.hostSig).
					Placeholder(i18n.T("remote.hostPlaceholder")).
					OnSubmit(a.remoteConnect).
					Label(i18n.T("remote.host")).
					Style(s.Grow(1), s.MinWidth(0))
				ui.Text(i18n.T("remote.port")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.TextInput(d.portSig).
					Placeholder(remote.DefaultPort(scheme)).
					OnSubmit(a.remoteConnect).
					Label(i18n.T("remote.port")).
					Style(s.Width(76))
			})
			formRow(i18n.T("remote.user"), func() {
				ui.TextInput(d.userSig).
					Placeholder(i18n.T("remote.userPlaceholder")).
					OnSubmit(a.remoteConnect).
					Label(i18n.T("remote.user")).
					Style(s.Grow(1), s.MinWidth(0))
			})
			if scheme == "smb" {
				formRow(i18n.T("remote.domain"), func() {
					ui.TextInput(d.domainSig).
						Placeholder(i18n.T("remote.domainPlaceholder")).
						OnSubmit(a.remoteConnect).
						Label(i18n.T("remote.domain")).
						Style(s.Grow(1), s.MinWidth(0))
				})
				formRow(i18n.T("remote.share"), func() {
					ui.TextInput(d.shareSig).
						Placeholder(i18n.T("remote.sharePlaceholder")).
						OnSubmit(a.remoteConnect).
						Label(i18n.T("remote.share")).
						Style(s.Grow(1), s.MinWidth(0))
				})
			}
			formRow(i18n.T("remote.passwordPlaceholder"), func() {
				placeholder := ""
				if scheme == "sftp" {
					placeholder = i18n.T("remote.sftpPasswordPlaceholder")
				}
				ui.TextInput(d.passSig).
					Password(true).
					Placeholder(placeholder).
					OnSubmit(a.remoteConnect).
					Label(i18n.T("remote.passwordPlaceholder")).
					Style(s.Grow(1), s.MinWidth(0))
			})
			if scheme == "sftp" {
				formRow(i18n.T("remote.identity"), func() {
					ui.TextInput(d.identitySig).
						Placeholder(i18n.T("remote.identityPlaceholder")).
						Label(i18n.T("remote.identity")).
						Style(s.Grow(1), s.MinWidth(0))
					compactBtn(i18n.T("action.browse"), nil, btnSecondary, false).OnClick(func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: i18n.T("remote.identity")})
						if err == nil && len(paths) > 0 {
							d.identity = paths[0]
							d.sync()
						}
					})
				})
				formRow(i18n.T("remote.passphrase"), func() {
					ui.TextInput(d.passphraseSig).
						Password(true).
						Placeholder(i18n.T("remote.passphrasePlaceholder")).
						OnSubmit(a.remoteConnect).
						Label(i18n.T("remote.passphrase")).
						Style(s.Grow(1), s.MinWidth(0))
				})
				ui.Text(i18n.T("remote.sftpHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text(i18n.T("remote.passwordHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Dynamic(func() {
			_ = d.rev.Get()
			if d.err != "" {
				ui.Text(d.err).Selectable().Style(s.FontSize(12), s.TextColor(palTokens.dangerFg))
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(i18n.T("dialog.cancel")).OnClick(a.closeRemoteDialog)
				label := i18n.T("remote.connect")
				if d.loading {
					label = i18n.T("remote.connecting")
				}
				ui.PrimaryButton(label).Disabled(d.loading || strings.TrimSpace(d.host) == "").OnClick(a.remoteConnect)
			})
		})
	})
}

func bookmarkTitle(b config.RemoteBookmark) string {
	str := b.Host
	if b.User != "" {
		str = b.User + "@" + str
	}
	if b.Port != "" {
		str += ":" + b.Port
	}
	if b.Share != "" {
		str += "/" + b.Share
	}
	return str
}

func formRow(label string, fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.Width(86), s.FontSize(12), s.SingleLine(true))
		fn()
	})
}

func (a *workspaceState) remoteBrowseView(d *remoteDialog) {
	ui.Dynamic(func() {
		_ = d.rev.Get()
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(d.ep.Scheme+"://"+bookmarkTitle(config.RemoteBookmark{Host: d.ep.Host, User: d.ep.User, Port: d.ep.Port})).
				Style(s.FontSize(12), s.FontWeight(s.Bold), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			compactBtn(i18n.T("remote.changeConnection"), nil, btnSecondary, false).OnClick(func() {
				if d.cancel != nil {
					d.cancel()
				}
				d.browse, d.loading, d.err = false, false, ""
				d.sync()
			})
		})
		if d.noList {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text(i18n.T("remote.noList")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.TextInput(d.manualSig).
					Placeholder(i18n.T("remote.manualPlaceholder")).
					OnSubmit(a.remoteChoose).
					Label(i18n.T("remote.manualPlaceholder")).
					Style(s.Width(s.Fill))
			})
		} else {
			items, jumps := d.crumbs()
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				compactBtn("↑", nil, btnSecondary, d.loading || len(items) <= 1).
					Label(i18n.T("remote.up")).Tooltip(i18n.T("remote.up")).
					OnClick(a.remoteUp)
				ui.Breadcrumbs(items, func(idx int) {
					if !d.loading && idx >= 0 && idx < len(jumps) {
						jumps[idx](a)
					}
				}).Label(i18n.T("remote.location")).Style(s.Grow(1), s.MinWidth(0))
				if d.loading {
					ui.Spinner().Style(s.Size(14, 14))
				}
			})
			entries := d.entries
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Radius(6), borderAttr(1, palTokens.cardBorder)).Children(func() {
				if len(entries) == 0 && !d.loading {
					ui.Column().Style(s.Grow(1), s.Width(s.Fill), styleCenter).Children(func() {
						ui.Text(i18n.T("remote.emptyDir")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					return
				}
				ui.List(entries, func(e remote.Entry) string { return e.Name }, func(e remote.Entry, row ui.ListRow) {
					full := child(d.ep.Scheme, d.dir, e.Name)
					ui.Row().Style(
						s.Height(30), s.Padding(0, 12+scrollbarTrackWidth, 0, 10), s.Gap(8), s.Align(s.Center),
						s.Background(func() s.Color {
							if !e.Dir && full == d.selected {
								return palTokens.baseBg
							}
							if row.Index()%2 == 1 {
								return palTokens.subtleSurface.Alpha(0.35)
							}
							return s.Transparent
						}),
					).Children(func() {
						icon, col := iconFile, s.Palette.TextMuted
						if e.Dir {
							icon, col = iconFolderOpen, palTokens.baseAccent
						}
						ui.Icon(icon).Style(s.Size(13, 13), s.TextColor(col))
						btn := ui.Button(e.Name).
							Label(e.Name).
							Disabled(d.loading || (d.pickDir && !e.Dir)).
							Style(
								s.Grow(1), s.MinWidth(0), s.Padding(2, 4), s.Justify(s.Start),
								s.BorderWidth(0), s.Background(s.Transparent),
							)
						if e.Dir {
							btn.Style(s.FontWeight(s.Bold))
						}
						btn.OnClick(func() { a.remoteOpenEntry(e) })
						btn.OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress && ev.Clicks == 2 && !e.Dir && !d.pickDir && !d.loading {
								d.selected = full
								a.remoteChoose()
							}
						})
						if !e.Dir {
							ui.Text(humanSize(e.Size)).Style(s.Width(72), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						}
						if !e.ModTime.IsZero() {
							ui.Text(e.ModTime.Local().Format("2006-01-02 15:04")).Style(s.Width(110), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						}
					})
				}).RowHeight(30).Style(s.Grow(1), s.Width(s.Fill))
			})
		}
		if d.err != "" {
			ui.Text(d.err).Selectable().Style(s.FontSize(12), s.TextColor(palTokens.dangerFg))
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			shown := d.selected
			if d.pickDir {
				shown = d.ep.URL(d.dir)
			}
			if shown == "" {
				shown = i18n.T("remote.selectHint")
			}
			ui.Text(shown).Tooltip(shown).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.Button(i18n.T("dialog.cancel")).OnClick(a.closeRemoteDialog)
			choose := i18n.T("remote.choose")
			if d.pickDir {
				choose = i18n.T("remote.chooseDir")
			}
			ui.PrimaryButton(choose).Disabled(!d.canChoose()).OnClick(a.remoteChoose)
		})
	})
}
