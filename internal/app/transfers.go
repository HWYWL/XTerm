package app

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"

	"finallyshell/internal/icons"
	"finallyshell/internal/remotefs"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type direction int

const (
	upload direction = iota
	download
)

type transferState int

const (
	transferWaiting transferState = iota
	transferRunning
	transferDone
	transferFailed
	transferCanceled
)

// maxRunning is how many transfers run at once; the others wait. A
// transfer of a folder copies several files at a time itself
// (remotefs.transferWorkers), so this is what has files going side by side
// when a selection of many files is uploaded or downloaded, one transfer
// each, as it is not much more than one folder's worth.
const maxRunning = 8

// transferJob copies one file or directory, src into dstDir.
type transferJob struct {
	id     int64
	sess   *Session
	sftp   *sftp.Client
	dir    direction
	src    string // a local path to upload, or a remote one to download
	dstDir string // the remote or local directory it goes into
	local  string // the local copy of a finished download

	// archive packs srcs, all in one folder, with tar on the server,
	// over an exec channel of ssh (archive.go); src is the first.
	archive bool
	srcs    []string
	ssh     *ssh.Client
	current string                // the file an archive transfer is at
	skipped remotefs.SkippedLinks // the links an archive download did not make

	state      transferState
	err        error
	done       int64
	total      int64 // -1 until counted
	speed      float64
	sampleAt   time.Time
	sampleDone int64
	cancel     context.CancelFunc

	// resume is what an earlier attempt copied of the files: a retry goes
	// on from it (remotefs.Resume). An archive has none.
	resume *remotefs.Resume

	// dst is the session a copy between two servers goes to, nil for an
	// upload or a download; toSFTP is that session's client.
	dst    *Session
	toSFTP *sftp.Client
}

func (t *transferJob) name() string {
	name := path.Base(t.src)
	if t.dir == upload {
		name = filepath.Base(t.src)
	}
	if len(t.srcs) > 1 {
		return locales.ArchiveItems(name, len(t.srcs)-1)
	}
	return name
}

func (t *transferJob) finished() bool { return t.state >= transferDone }

// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
type transferQueue struct {
	jobs    []*transferJob
	running int
	nextID  int64
	list    ListState

	popover downloadsPopover // the file panel's Downloads popover (downloads.go)
	shown   taskbarState     // what the app's icon shows of them
}

func (q *transferQueue) init() {}

// active counts the transfers waiting or running.
func (q *transferQueue) active() int {
	n := 0
	for _, t := range q.jobs {
		if !t.finished() {
			n++
		}
	}
	return n
}

func (q *transferQueue) cancelSession(s *Session) {
	for _, t := range q.jobs {
		if (t.sess == s || t.dst == s) && !t.finished() {
			t.stop()
		}
	}
}

func (t *transferJob) stop() {
	if t.cancel != nil {
		t.cancel()
	}
	if t.state == transferWaiting {
		t.state = transferCanceled
	}
}

// replaceQuestion asks before a transfer replaces items of the same name.
type replaceQuestion struct {
	count int
	dir   string
	yes   func()
}

// upload sends local files and folders into the remote directory dir of
// s, asking first when names are taken.
func (a *App) upload(s *Session, paths []string, dir string) { a.uploadAs(s, paths, dir, false) }

// uploadAs uploads as upload does; with archive, all of paths in one
// transfer, packed with tar.
func (a *App) uploadAs(s *Session, paths []string, dir string, archive bool) {
	sc := s.sftp
	if sc == nil || len(paths) == 0 {
		return
	}
	paths = slices.Clone(paths)
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = filepath.Base(p)
	}
	client := s.client
	start := func() {
		if archive {
			a.enqueue(&transferJob{sess: s, sftp: sc, ssh: client, dir: upload, archive: true, src: paths[0], srcs: paths, dstDir: dir})
			return
		}
		for _, p := range paths {
			a.enqueue(&transferJob{sess: s, sftp: sc, dir: upload, src: p, dstDir: dir})
		}
	}
	go func() {
		taken := remotefs.RemoteExisting(sc, dir, names)
		a.post(func() {
			if len(taken) > 0 {
				a.replace = &replaceQuestion{count: len(taken), dir: dir, yes: start}
				return
			}
			start()
		})
	}()
}

// download fetches the names in s's current directory into the local
// directory dir; for "", into the download folder of the settings, or
// where the user chooses when they ask for each download.
func (a *App) download(s *Session, names []string, dir string) {
	a.downloadFrom(s, s.files.cwd, names, dir, false)
}

// downloadFrom downloads as download does, the names in the remote
// directory from; with archive, all of them in one transfer, packed with
// tar.
func (a *App) downloadFrom(s *Session, from string, names []string, dir string, archive bool) {
	sc := s.sftp
	if sc == nil || len(names) == 0 || from == "" {
		return
	}
	if dir == "" {
		if a.settings.AskDownloadDir {
			a.pickAndDownloadFrom(s, from, names, archive)
			return
		}
		dir = a.downloadDir()
	}
	client := s.client
	start := func() {
		srcs := make([]string, len(names))
		for i, n := range names {
			srcs[i] = path.Join(from, n)
		}
		if archive {
			a.enqueue(&transferJob{sess: s, sftp: sc, ssh: client, dir: download, archive: true, src: srcs[0], srcs: srcs, dstDir: dir})
			return
		}
		for _, src := range srcs {
			a.enqueue(&transferJob{sess: s, sftp: sc, dir: download, src: src, dstDir: dir})
		}
	}
	if taken := remotefs.LocalExisting(dir, names); len(taken) > 0 {
		a.replace = &replaceQuestion{count: len(taken), dir: dir, yes: start}
		return
	}
	start()
}

// copyTargets are the sessions a copy of s's files can go to: the other
// connected SSH sessions with a folder open.
func (a *App) copyTargets(s *Session) []*Session {
	var out []*Session
	for _, t := range a.sessions {
		if t == s || t.Host == nil || t.sftp == nil || t.status != statusConnected || t.files.cwd == "" {
			continue
		}
		out = append(out, t)
	}
	return out
}

// copyToSession copies the names of s's folder into dst's folder, on its
// server: the data goes through this machine, from one server to the
// other. What is there already is asked about once.
func (a *App) copyToSession(s *Session, names []string, dst *Session) {
	if s.sftp == nil || dst.sftp == nil || len(names) == 0 {
		return
	}
	from, to := s.files.cwd, dst.files.cwd
	if from == "" || to == "" {
		return
	}
	srcs := make([]string, len(names))
	for i, n := range names {
		srcs[i] = path.Join(from, n)
	}
	start := func() {
		for _, src := range srcs {
			a.enqueue(&transferJob{sess: s, sftp: s.sftp, dst: dst, toSFTP: dst.sftp, src: src, dstDir: to})
		}
	}
	if taken := remotefs.RemoteExisting(dst.sftp, to, names); len(taken) > 0 {
		a.replace = &replaceQuestion{count: len(taken), dir: to, yes: start}
		return
	}
	start()
}

// pickAndUpload uploads files, or a folder, the user chooses into the
// remote folder dir.
func (a *App) pickAndUpload(s *Session, dir string, folder bool) {
	if s.sftp == nil || dir == "" {
		return
	}
	title := locales.ChooseUploadFiles()
	if folder {
		title = locales.ChooseUploadFolder()
	}
	go func() {
		paths, err := a.plat.OpenFiles(title, folder)
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.upload(s, paths, dir) })
	}()
}

func (a *App) pickAndDownload(s *Session, names []string) {
	a.pickAndDownloadFrom(s, s.files.cwd, names, false)
}

func (a *App) pickAndDownloadFrom(s *Session, from string, names []string, archive bool) {
	title := locales.ChooseDownloadFolder()
	go func() {
		dir, err := a.plat.ChooseFolder(WindowMain, title)
		if err != nil || dir == "" {
			return
		}
		a.post(func() { a.downloadFrom(s, from, names, dir, archive) })
	}()
}

func (a *App) enqueue(t *transferJob) {
	q := &a.transfers
	q.nextID++
	t.id, t.total = q.nextID, -1
	q.jobs = append(q.jobs, t)
	a.pump()
	a.showTransfers()
}

// pump starts waiting transfers while fewer than maxRunning run.
func (a *App) pump() {
	q := &a.transfers
	for _, t := range q.jobs {
		if q.running >= maxRunning {
			return
		}
		if t.state == transferWaiting {
			a.run(t)
		}
	}
}

func (a *App) run(t *transferJob) {
	q := &a.transfers
	q.running++
	t.state = transferRunning
	if t.resume == nil && !t.archive && t.dst == nil {
		t.resume = &remotefs.Resume{}
	}
	t.sampleAt = time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	var last time.Time
	report := func(done int64, file string) {
		if now := time.Now(); now.Sub(last) >= 150*time.Millisecond {
			last = now
			a.postData(func() bool {
				t.progress(done, now)
				t.current = file
				a.showTransfers()
				return true
			})
		}
	}
	go func() {
		local, skipped, err := a.transfer(ctx, t, report)
		a.post(func() {
			cancel()
			q.running--
			t.current = ""
			if t.total < 0 { // an archive done before it was measured
				t.total = t.done
			}
			switch {
			case err == nil:
				t.state, t.done, t.local, t.skipped = transferDone, t.total, local, skipped
			case remotefs.IsCanceled(err):
				t.state = transferCanceled
			default:
				t.state, t.err = transferFailed, err
			}
			if t.dir == upload {
				a.refreshIfShowing(t.sess, t.dstDir)
			}
			a.pump()
			a.showTransfers()
		})
	}()
}

// transfer measures t and copies it, on its goroutine, telling report
// how far it is, and returns the local copy of a download, and the links
// an archive download did not make.
func (a *App) transfer(ctx context.Context, t *transferJob, report remotefs.ArchiveProgress) (string, remotefs.SkippedLinks, error) {
	local, err := a.copyFiles(ctx, t, report)
	if err != nil || !t.archive || t.dir != download {
		return local, remotefs.SkippedLinks{}, err
	}
	return remotefs.DownloadArchive(ctx, t.ssh, t.srcs, t.dstDir, report)
}

// copyFiles is transfer, but for archive downloads, which it only
// prepares: their data goes through tar, not through the files here.
func (a *App) copyFiles(ctx context.Context, t *transferJob, report remotefs.ArchiveProgress) (string, error) {
	if t.dir == download {
		// The download folder of the settings may be gone.
		if err := os.MkdirAll(t.dstDir, 0o755); err != nil {
			return "", err
		}
	}
	// Measured while the copy runs already: walking a remote tree of many
	// folders takes round trips of its own, and the first bytes need not
	// wait for the total.
	go func() {
		if total, err := t.measure(ctx); err == nil {
			a.postData(func() bool {
				if t.state == transferRunning && t.total < 0 {
					t.total = total
					a.showTransfers()
					return true
				}
				return false
			})
		}
	}()
	if t.archive {
		if t.dir == upload {
			return "", remotefs.UploadArchive(ctx, t.ssh, t.srcs, t.dstDir, report)
		}
		return "", nil
	}
	progress := func(done int64) { report(done, "") }
	if t.dst != nil {
		return "", remotefs.Copy(ctx, t.sftp, t.toSFTP, t.src, t.dstDir, progress)
	}
	if t.dir == upload {
		return "", remotefs.Upload(ctx, t.sftp, t.src, t.dstDir, progress, t.resume)
	}
	return remotefs.Download(ctx, t.sftp, t.src, t.dstDir, progress, t.resume)
}

// measure counts the bytes t copies.
func (t *transferJob) measure(ctx context.Context) (int64, error) {
	switch {
	case t.dst != nil:
		return remotefs.RemoteSize(t.sftp, t.src)
	case t.archive && t.dir == upload:
		return remotefs.LocalArchiveSize(t.srcs)
	case t.archive:
		return remotefs.RemoteArchiveSize(ctx, t.sftp, t.srcs)
	case t.dir == upload:
		return remotefs.LocalSize(t.src)
	}
	return remotefs.RemoteSize(t.sftp, t.src)
}

// progress records done bytes, and the speed over the last second.
func (t *transferJob) progress(done int64, now time.Time) {
	t.done = done
	if dt := now.Sub(t.sampleAt).Seconds(); dt >= 1 {
		t.speed = float64(done-t.sampleDone) / dt
		t.sampleAt, t.sampleDone = now, done
	}
}

func (a *App) clearFinished() {
	a.transfers.jobs = slices.DeleteFunc(a.transfers.jobs, (*transferJob).finished)
}

// transferPanel is the Transfers tab: the transfers of every session,
// whichever tab is shown, a local terminal's too. Each row acts on its
// own transfer's session (transferRow), never on the tab shown.
func (a *App) transferPanel() {
	dataView(func() {
		q := &a.transfers
		ui.Column().Style(style.Grow(1)).Children(func() {
			ui.Row().Style(style.Padding(4, 8), style.Gap(8), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Spacer()
				ui.Button(locales.ClearFinished()).Disabled(len(q.jobs) == a.transfers.active()).OnClick(func() {
					defer touch()

					a.clearFinished()
				})
			})
			jobs := q.jobs
			q.list.Key = func(i int) any { return jobs[i].id }
			// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: listView(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
			listView(&q.list, len(jobs), func(i int) {
				a.transferRow(jobs[i])
			}).Style(style.Grow(1)).Children(func() {
				if len(jobs) == 0 {
					widgets.Muted(locales.TransfersEmpty()).Style(style.Padding(12))
				}
			})
		})
	})
}

// transferRow is a transfer in the Transfers tab and in the Downloads
// popover: its name, where it goes, its progress or how it ended, and
// what can be done with it.
func (a *App) transferRow(t *transferJob) {
	row := ui.Row().Style(style.Gap(10), style.Padding(6, 10), style.BorderColor(colors.rowLine), style.BorderWidth(0, 0, 1, 0))
	row.Children(func() {
		ic, dirLabel, dest := icons.Get("upload"), locales.UploadDirection(), t.sess.label()+":"+t.dstDir
		if t.dir == download {
			ic, dirLabel, dest = icons.Get("download"), locales.DownloadDirection(), t.dstDir
		}
		if t.archive {
			dirLabel = t.archiveLabel()
		}
		if t.dst != nil {
			ic, dirLabel, dest = icons.Get("copy"), locales.CopyDirection(), t.dst.label()+":"+t.dstDir
		}
		ui.Icon(ic).Style(style.FontSize(16), style.TextColor(theme.TextMuted))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Text(t.name()).Style(style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				widgets.Muted(dirLabel+" → "+dest).Style(style.FontSize(11.5), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			})
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch t.state {
			case transferWaiting:
				widgets.Muted(locales.TransferWaiting()).Style(style.FontSize(11.5))
			case transferRunning:
				frac := -1.0
				if t.total > 0 {
					frac = float64(t.done) / float64(t.total)
				} else if t.total == 0 {
					frac = 1
				}
				ui.ProgressBar(frac).Label(t.name())
				if t.total >= 0 {
					widgets.Muted(t.progressText()).Style(style.FontSize(11.5), style.SingleLine(true))
				}
				if t.current != "" {
					t.currentLine()
				}
			case transferDone:
				ui.Text(locales.TransferDone()).Style(style.FontSize(11.5), style.TextColor(theme.Success))
				skippedLinesOf(t.skipped)
			case transferCanceled:
				widgets.Muted(locales.TransferCanceled()).Style(style.FontSize(11.5))
				t.resumeHint()
			case transferFailed:
				ui.Text(locales.TransferFailed(transferErrorText(t.err))).Style(style.FontSize(11.5), style.TextColor(theme.Danger), style.MaxLines(2))
				t.resumeHint()
			}
		})
		switch {
		case !t.finished():
			widgets.IconButton("x", locales.Cancel()).OnClick(func() {
				defer touch()

				a.cancelTransfer(t)
			})
		case t.state == transferFailed || t.state == transferCanceled:
			if a.canRetryOverSFTP(t) {
				smallButton(locales.RetryOverSftp()).OnClick(func() {
					defer touch()

					a.retryOverSFTP(t)
				})
			}
			ok := a.canRetry(t)
			widgets.IconButton("rotate-cw", locales.Retry()).Disabled(!ok).OnClick(func() {
				defer touch()

				if ok {
					a.retry(t)
				}
			})
		case t.state == transferDone && t.local != "":
			widgets.IconButton("external-link", locales.OpenFile()).OnClick(func() {
				defer touch()

				a.openDownload(t)
			})
			widgets.IconButton("folder", locales.ShowInFolder()).OnClick(func() {
				defer touch()

				a.plat.ShowInFolder(t.local)
			})
		}
	})
}

// resumeHint says what a retry of t goes on from, when an earlier attempt
// left a part of its files. Archive transfers keep none.
func (t *transferJob) resumeHint() {
	if t.archive || t.dst != nil || t.resume == nil {
		return
	}
	if n := t.resume.Done(); n > 0 {
		widgets.Muted(locales.TransferResumeHint(formatSize(n))).Style(style.FontSize(11), style.SingleLine(true))
	}
}

// progressText is how far a running transfer is: the bytes done of all,
// the speed, and the time left once there is a speed.
func (t *transferJob) progressText() string {
	done, total := formatSize(t.done), formatSize(t.total)
	speed := formatSize(int64(t.speed))
	if t.speed <= 0 || t.done >= t.total {
		return locales.TransferProgress(done, total, speed)
	}
	left := time.Duration(float64(t.total-t.done) / t.speed * float64(time.Second))
	return locales.TransferProgressLeft(done, total, speed, formatTimeLeft(left))
}

// formatTimeLeft is d as a clock: 0:07, 4:05, 1:02:03.
func formatTimeLeft(d time.Duration) string {
	s := int64(d.Round(time.Second) / time.Second)
	if s < 3600 {
		return fmt.Sprintf("%d:%02d", s/60, s%60)
	}
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
}
