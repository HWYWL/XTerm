package app

import (
	"context"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// objectTransfer is one upload or download of the object panel, shown as
// the transfers page shows the shell's: the file, how far it is, how fast,
// and the button that stops it.
type objectTransfer struct {
	id       int
	upload   bool
	name     string
	where    string // the local file, or the key
	total    int64
	done     atomic.Int64
	reported atomic.Int64 // the bytes the meter has heard of
	startAt  time.Time
	ended    time.Time
	err      error
	cancel   context.CancelFunc
	removed  bool
}

// addObjectTransfer puts t in the panel's list, under the next id.
func (s *Session) addObjectTransfer(t *objectTransfer) {
	f := &s.objects
	f.transferSeq++
	t.id = f.transferSeq
	f.transfers = append(f.transfers, t)
}

// report records how far the transfer is, and tells the meter of the bytes
// since the last report: the traffic moves as the file does.
func (t *objectTransfer) report(s *Session, done int64) {
	t.done.Store(done)
	for {
		last := t.reported.Load()
		if done-last < 64<<10 {
			return
		}
		if t.reported.CompareAndSwap(last, done) {
			t.send(s, done-last)
			return
		}
	}
}

// send is the meter's note of n bytes.
func (t *objectTransfer) send(s *Session, n int64) {
	if n <= 0 {
		return
	}
	if t.upload {
		s.noteObjectWritten(n)
	} else {
		s.noteObjectRead(n)
	}
}

// finish ends the transfer, with the bytes it still had to report.
func (t *objectTransfer) finish(s *Session, err error) {
	t.err = err
	t.ended = time.Now()
	if err == nil {
		t.done.Store(t.total)
	}
	done := t.done.Load()
	if rest := done - t.reported.Load(); rest > 0 && t.reported.CompareAndSwap(t.reported.Load(), done) {
		t.send(s, rest)
	}
}

// running tells whether the transfer is still under way.
func (t *objectTransfer) running() bool { return t.ended.IsZero() }

// ratio is how much of the file has gone, 0 to 1.
func (t *objectTransfer) ratio() float64 {
	if t.total <= 0 {
		if t.ended.IsZero() {
			return 0
		}
		return 1
	}
	return min(1, float64(t.done.Load())/float64(t.total))
}

// rate is the average bytes a second since it began.
func (t *objectTransfer) rate() float64 {
	elapsed := t.ended.Sub(t.startAt).Seconds()
	if t.ended.IsZero() {
		elapsed = time.Since(t.startAt).Seconds()
	}
	if elapsed <= 0 {
		return 0
	}
	return float64(t.done.Load()) / elapsed
}

// remaining is how long the rest takes at the average rate.
func (t *objectTransfer) remaining() time.Duration {
	if !t.running() || t.total <= t.done.Load() {
		return 0
	}
	rate := t.rate()
	if rate <= 0 {
		return 0
	}
	return time.Duration(float64(t.total-t.done.Load()) / rate * float64(time.Second))
}

// progressReader is the reader of a download, which reports what it read.
type progressReader struct {
	r io.Reader
	s *Session
	t *objectTransfer
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.t.report(p.s, p.t.done.Load()+int64(n))
	}
	return n, err
}

// objectTransferTray is the list under the file panel: what is going where,
// how far, and how fast, with a button to stop a running one and to clear
// the finished ones.
func (a *App) objectTransferTray(s *Session) {
	f := &s.objects
	kept := f.transfers[:0]
	for _, t := range f.transfers {
		if !t.removed {
			kept = append(kept, t)
		}
	}
	f.transfers = kept
	if len(f.transfers) == 0 {
		return
	}
	running := 0
	finished := 0
	for _, t := range f.transfers {
		if t.running() {
			running++
		} else {
			finished++
		}
	}
	ui.Column().Style(style.BorderColor(colors.line), style.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Row().Style(style.Padding(3, 10), style.Gap(6), style.Align(style.Center)).Children(func() {
			head := fmt.Sprintf(locales.ObjectTransfersRunning(), running)
			if running == 0 {
				head = locales.ObjectTransfersDone()
			}
			ui.Text(head).Style(style.FontSize(11))
			ui.Spacer()
			if finished > 0 {
				// TODO(mygo 1.0): this handler changes f.transfers, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.ObjectClearFinished()).OnClick(func() {
					defer touch()

					kept := f.transfers[:0]
					for _, t := range f.transfers {
						if t.running() {
							kept = append(kept, t)
						}
					}
					f.transfers = kept
				})
			}
		})
		rows := 0
		for _, t := range f.transfers {
			if rows == 4 {
				break
			}
			rows++
			a.objectTransferRow(s, t)
		}
	})
}

// objectTransferRow is one transfer: its file, its bar, and its numbers.
func (a *App) objectTransferRow(s *Session, t *objectTransfer) {
	color := colors.rx
	icon := "download"
	if t.upload {
		color, icon = colors.tx, "upload"
	}
	if t.err != nil {
		color = theme.Danger
	}
	ui.Column().Style(style.Gap(2), style.Padding(2, 10)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Icon(icons.Get(icon)).Style(style.FontSize(11), style.TextColor(color))
			ui.Text(t.name).Style(style.FontSize(11.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).Tooltip(t.where)
			ui.Spacer()
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if t.running() {
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
				if widgets.IconButton("x", locales.Cancel()).Clicked() {
					if t.cancel != nil {
						t.cancel()
					}
					return
				}
			} else if widgets.IconButton("x", locales.ObjectClear()).Clicked() {
				t.removed = true
			}
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(5), style.Radius(3), style.Background(colors.line), style.Overflow(style.Clip)).Children(func() {
			// TODO(mygo 1.0): .WidthPercent(float32(t.ratio() * 100)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(style.Percent(
				float32(t.ratio()*100))), style.Background(color))
		})
		text := fmt.Sprintf("%s / %s · %s", formatSize(t.done.Load()), formatSize(t.total), formatRate(t.rate()))
		if rem := t.remaining(); rem > 0 {
			text += " · " + fmt.Sprintf(locales.ObjectTransferRemaining(), clockText(rem))
		}
		if t.err != nil {
			text = describeError(t.err)
		}
		line := ui.Text(text).Style(style.FontSize(10.5), style.SingleLine(true)).Tooltip(text)
		if t.err != nil {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			line.TextColor(theme.Danger)
		} else {
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			line.TextColor(theme.TextMuted)
		}
	})
}

// clockText is d as minutes and seconds, as a transfer's rest.
func clockText(d time.Duration) string {
	d = d.Round(time.Second)
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}
