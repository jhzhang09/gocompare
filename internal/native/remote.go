package native

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/document"
	"gocompare/internal/i18n"
	"gocompare/internal/remote"
)

// remoteTimeout 限制单次远程读写；超时后任务结束并报错，界面恢复可操作。
const remoteTimeout = 2 * time.Minute

// remoteInputError 记录失败的远程地址，界面据此决定是否询问密码。
type remoteInputError struct {
	raw string
	err error
}

func (e *remoteInputError) Error() string {
	return remote.Redact(e.raw) + ": " + friendlyRemoteError(e.err)
}
func (e *remoteInputError) Unwrap() error { return e.err }

// passwordPrompt 是等待用户输入的密码请求；retry 在提交后重新执行原操作。
type passwordPrompt struct {
	// passphrase 为真时询问的是 SFTP 私钥口令而不是登录密码。
	passphrase bool
	key        string
	label      string
	again      bool
	input      string
	retry      func()
	opened     bool
	openedSig  *ui.Signal[bool]
	inputSig   *ui.Signal[string]
}

// hostKeyPrompt 是等待用户确认的未知 SSH 主机密钥。
type hostKeyPrompt struct {
	err       *remote.HostKeyError
	retry     func()
	opened    bool
	openedSig *ui.Signal[bool]
}

// remoteAuth 是界面线程复制出的凭据快照，后台任务只读不写；键为 remote.CredentialKey。
type remoteAuth struct {
	passwords   map[string]string
	identities  map[string]string
	passphrases map[string]string
}

// apply 为存储补上内存中的密码与 SFTP 私钥；URL 自带的密码优先。
func (r remoteAuth) apply(raw string, store remote.Store) {
	key := remote.CredentialKey(raw)
	if pass := r.passwords[key]; pass != "" && !remote.HasPassword(store) {
		remote.SetPassword(store, pass)
	}
	if st, ok := store.(*remote.SFTP); ok {
		if r.identities[key] != "" {
			st.IdentityFiles = []string{r.identities[key]}
		}
		st.Passphrase = r.passphrases[key]
	}
}

func openInput(ctx context.Context, path string, missing bool, auth remoteAuth) (*document.File, error) {
	if !remote.IsURL(path) {
		return readInput(ctx, path, missing)
	}
	store, rel, err := remote.ParseURL(path)
	if err != nil {
		return nil, err
	}
	auth.apply(path, store)
	src := remote.File{Store: store, Path: rel, Timeout: remoteTimeout}
	f, err := document.ReadRemote(ctx, remote.Redact(path), src)
	if missing && errors.Is(err, fs.ErrNotExist) {
		return document.EmptyRemote(remote.Redact(path), src), nil
	}
	if err != nil {
		return nil, &remoteInputError{raw: path, err: err}
	}
	return f, nil
}

func readInputBytes(ctx context.Context, path string, max int64, auth remoteAuth) ([]byte, error) {
	if !remote.IsURL(path) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		if max > 0 {
			data, err := io.ReadAll(io.LimitReader(f, max+1))
			if err != nil {
				return nil, err
			}
			if int64(len(data)) > max {
				return nil, fmt.Errorf("%s exceeds %d bytes limit", path, max)
			}
			return data, nil
		}
		return io.ReadAll(f)
	}
	store, rel, err := remote.ParseURL(path)
	if err != nil {
		return nil, err
	}
	auth.apply(path, store)
	src := remote.File{Store: store, Path: rel, Timeout: remoteTimeout}
	data, err := src.Read(ctx)
	if err != nil {
		return nil, &remoteInputError{raw: path, err: err}
	}
	if max > 0 && int64(len(data)) > max {
		return nil, fmt.Errorf("%s exceeds %d bytes limit", remote.Redact(path), max)
	}
	return data, nil
}

func openInputTemp(ctx context.Context, path string, max int64, auth remoteAuth) (string, func(), error) {
	if !remote.IsURL(path) {
		return path, func() {}, nil
	}
	data, err := readInputBytes(ctx, path, max, auth)
	if err != nil {
		return "", func() {}, err
	}
	ext := filepath.Ext(path)
	tmp, err := os.CreateTemp("", "gocompare-remote-*"+ext)
	if err != nil {
		return "", func() {}, err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return "", func() {}, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return "", func() {}, err
	}
	return name, func() { _ = os.Remove(name) }, nil
}

func (a *workspaceState) takeURLPasswords() remoteAuth {
	if a.remoteSecrets == nil {
		a.remoteSecrets = map[string]string{}
	}
	for i, p := range a.paths {
		if !remote.IsURL(p) {
			continue
		}
		if pass := remote.PasswordOf(p); pass != "" {
			a.remoteSecrets[remote.CredentialKey(p)] = pass
			a.paths[i] = remote.Redact(p)
		}
	}
	return remoteAuth{passwords: maps.Clone(a.remoteSecrets), identities: maps.Clone(a.remoteIdentities), passphrases: maps.Clone(a.remotePassphrases)}
}

func (a *workspaceState) handleRemoteError(err error, retry func()) bool {
	var hostKey *remote.HostKeyError
	if errors.As(err, &hostKey) {
		a.hostKeyPrompt = &hostKeyPrompt{err: hostKey, retry: retry, opened: true, openedSig: ui.NewSignal(true)}
		a.bump()
		return true
	}
	var input *remoteInputError
	if !errors.As(err, &input) {
		return false
	}
	if errors.Is(err, remote.ErrKeyPassphrase) || errors.Is(err, remote.ErrKeyPassphraseWrong) {
		key := remote.CredentialKey(input.raw)
		a.passwordPrompt = &passwordPrompt{
			passphrase: true, key: key, label: remote.Redact(input.raw),
			again: errors.Is(err, remote.ErrKeyPassphraseWrong), retry: retry,
			opened: true, openedSig: ui.NewSignal(true), inputSig: ui.NewSignal(""),
		}
		a.bump()
		return true
	}
	if !errors.Is(err, remote.ErrAuth) {
		return false
	}
	store, _, perr := remote.ParseURL(input.raw)
	if perr != nil || !remote.AcceptsPassword(store) {
		return false
	}
	key := remote.CredentialKey(input.raw)
	_, tried := a.remoteSecrets[key]
	a.passwordPrompt = &passwordPrompt{
		key: key, label: remote.Redact(input.raw),
		again: tried || remote.HasPassword(store), retry: retry,
		opened: true, openedSig: ui.NewSignal(true), inputSig: ui.NewSignal(""),
	}
	a.bump()
	return true
}

func (a *workspaceState) submitPassword() {
	p := a.passwordPrompt
	if p == nil {
		return
	}
	if p.inputSig != nil && p.inputSig.Peek() != "" {
		p.input = p.inputSig.Peek()
	}
	a.passwordPrompt = nil
	if p.passphrase {
		if a.remotePassphrases == nil {
			a.remotePassphrases = map[string]string{}
		}
		a.remotePassphrases[p.key] = p.input
	} else {
		if a.remoteSecrets == nil {
			a.remoteSecrets = map[string]string{}
		}
		a.remoteSecrets[p.key] = p.input
	}
	a.bump()
	if p.retry != nil {
		p.retry()
	}
}

func (a *workspaceState) trustHostKey() {
	p := a.hostKeyPrompt
	if p == nil {
		return
	}
	a.hostKeyPrompt = nil
	if err := p.err.Trust(); err != nil {
		a.err = err.Error()
		a.bump()
		return
	}
	a.bump()
	if p.retry != nil {
		p.retry()
	}
}

func (a *workspaceState) remoteDialogs() {
	ui.DynamicOn(func() *passwordPrompt { _ = a.rev.Get(); return a.passwordPrompt }, func(p *passwordPrompt) {
		if p == nil {
			return
		}
		if p.openedSig == nil {
			p.openedSig = ui.NewSignal(p.opened)
		}
		if p.inputSig == nil {
			p.inputSig = ui.NewSignal(p.input)
		}
		watchChanges(p.inputSig, func(v string) { p.input = v })
		watchChanges(p.openedSig, func(open bool) {
			p.opened = open
			if !open && a.passwordPrompt == p {
				a.passwordPrompt = nil
				a.bump()
			}
		})
		title, field, rejected := "remote.passwordTitle", "remote.passwordPlaceholder", "remote.passwordRejected"
		if p.passphrase {
			title, field, rejected = "remote.passphraseTitle", "remote.passphrase", "remote.errKeyPassphraseWrong"
		}
		ui.Dialog(p.openedSig, func(panel ui.Element) {
			panel.Label(i18n.T(title)).Style(s.Width(440), s.Padding(18, 20), s.Gap(12), s.Radius(12))
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Text(i18n.T(title)).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(p.label).Selectable().Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				if p.again {
					ui.Text(i18n.T(rejected)).Style(s.FontSize(12), s.TextColor(palTokens.dangerFg))
				}
				ui.TextInput(p.inputSig).
					Password(true).
					Placeholder(i18n.T(field)).
					OnSubmit(a.submitPassword).
					Label(i18n.T(field)).
					AutoFocus().
					Style(s.Width(s.Fill))
				ui.Text(i18n.T("remote.passwordHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
					ui.Button(i18n.T("dialog.cancel")).OnClick(func() {
						a.passwordPrompt = nil
						a.bump()
					})
					ui.PrimaryButton(i18n.T("remote.connect")).OnClick(a.submitPassword)
				})
			})
		})
	})

	ui.DynamicOn(func() *hostKeyPrompt { _ = a.rev.Get(); return a.hostKeyPrompt }, func(p *hostKeyPrompt) {
		if p == nil {
			return
		}
		if p.openedSig == nil {
			p.openedSig = ui.NewSignal(p.opened)
		}
		watchChanges(p.openedSig, func(open bool) {
			p.opened = open
			if !open && a.hostKeyPrompt == p {
				a.hostKeyPrompt = nil
				a.bump()
			}
		})
		ui.Dialog(p.openedSig, func(panel ui.Element) {
			panel.Label(i18n.T("remote.hostKeyTitle")).Style(s.Width(500), s.Padding(18, 20), s.Gap(12), s.Radius(12))
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Text(i18n.T("remote.hostKeyTitle")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(i18n.TArgs("remote.hostKeyDesc", p.err.Host)).Style(s.FontSize(12))
				ui.Text(p.err.KeyType+"  "+p.err.Fingerprint).Selectable().Style(s.FontSize(12), s.FontWeight(s.Bold))
				ui.Text(i18n.TArgs("remote.hostKeyFile", p.err.KnownHosts)).Selectable().Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
					ui.Button(i18n.T("dialog.cancel")).OnClick(func() {
						a.hostKeyPrompt = nil
						a.bump()
					})
					ui.PrimaryButton(i18n.T("remote.trustConnect")).OnClick(a.trustHostKey)
				})
			})
		})
	})
}

func friendlyRemoteError(err error) string {
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, remote.ErrHostKeyChanged):
		return i18n.T("remote.errHostKeyChanged") + "\n" + err.Error()
	case errors.Is(err, remote.ErrKeyPassphrase):
		return i18n.T("remote.errKeyPassphrase")
	case errors.Is(err, remote.ErrKeyPassphraseWrong):
		return i18n.T("remote.errKeyPassphraseWrong")
	case strings.Contains(err.Error(), "read identity") && errors.Is(err, fs.ErrNotExist):
		return i18n.T("remote.errKeyMissing")
	case errors.Is(err, fs.ErrNotExist):
		return i18n.T("remote.errNotFound")
	case strings.Contains(err.Error(), "parse identity"):
		return i18n.T("remote.errKeyInvalid")
	case errors.Is(err, remote.ErrAuth):
		return i18n.T("remote.errAuth")
	case errors.Is(err, context.DeadlineExceeded):
		return i18n.T("remote.errTimeout")
	case errors.Is(err, syscall.ECONNREFUSED):
		return i18n.T("remote.errRefused")
	case errors.As(err, &dnsErr):
		return i18n.T("remote.errNoHost")
	}
	return err.Error()
}
