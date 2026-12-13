package native

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"gocompare/internal/i18n"
	"gocompare/internal/media"
)

// loadMedia 在后台读取两侧 ID3v2 标签。失败时清空标签，不交给文本比较。
// 这里不解码音频，视图只展示已经读到的文本。
func (a *workspaceState) loadMedia() {
	paths := a.paths
	a.mediaGen++
	gen := a.mediaGen
	auth := a.takeURLPasswords()
	a.job(func(ctx context.Context) {
		leftPath, leftClean, err := openInputTemp(ctx, paths[0], 128<<20, auth)
		defer leftClean()
		var left media.Tags
		if err == nil {
			left, err = media.Open(ctx, leftPath)
		}
		var right media.Tags
		if err == nil {
			var rightPath string
			var rightClean func()
			rightPath, rightClean, err = openInputTemp(ctx, paths[1], 128<<20, auth)
			defer rightClean()
			if err == nil {
				right, err = media.Open(ctx, rightPath)
			}
		}
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		a.publish(func() {
			if gen != a.mediaGen {
				return
			}
			a.busy = false
			if err != nil {
				if !a.handleRemoteError(err, a.load) {
					a.err = err.Error()
				}
				a.clearMedia()
				return
			}
			a.mediaLeft = left
			a.mediaRight = right
			a.mediaReady = true
			a.err = ""
			a.message = i18n.T("media.loaded")
		})
	})
}

func (a *workspaceState) clearMedia() {
	a.mediaLeft = media.Tags{}
	a.mediaRight = media.Tags{}
	a.mediaReady = false
}

// mediaView 只显示已加载的标签。没有播放控件，时间推进不会改这些文本。
func (a *workspaceState) mediaView() {
	ui.Dynamic(func() {
		_ = a.rev.Get()
		ui.Row().Style(styleSubHeaderRow).Children(func() {
			ui.Icon(iconMediaTag).Style(s.Size(13, 13), s.TextColor(palTokens.baseAccent))
			ui.Text(i18n.T("media.header")).Style(s.FontSize(11), s.FontWeight(s.Bold))
			statusPill(i18n.T("media.noPlayback"), palTokens.sameFg, palTokens.sameBg)
			if a.mediaReady {
				diffs := mediaDiffCount(a.mediaLeft, a.mediaRight)
				if diffs == 0 {
					statusPill(i18n.T("dir.equal"), palTokens.sameFg, palTokens.sameBg)
				} else {
					statusPill(i18n.TArgs("table.diffCount", diffs), palTokens.diffFg, palTokens.diffBg)
				}
			}
		})

		if !a.mediaReady {
			if a.err == "" {
				a.modeEmptyView(kindMedia)
			}
			return
		}

		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(14, 16), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				sides := [2]media.Tags{a.mediaLeft, a.mediaRight}
				tagsKeys := [2]string{"media.leftTags", "media.rightTags"}
				titleKeys := [2]string{"media.leftTitle", "media.rightTitle"}
				artistKeys := [2]string{"media.leftArtist", "media.rightArtist"}
				albumKeys := [2]string{"media.leftAlbum", "media.rightAlbum"}
				for side := 0; side < 2; side++ {
					self, other := sides[side], sides[1-side]
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Padding(14, 16), s.Gap(8), styleCard).Children(func() {
						ui.Row().Style(s.Gap(6), s.Margin(0, 0, 4), s.Align(s.Center)).Children(func() {
							sideBadge(side)
							ui.Text(i18n.T(tagsKeys[side])).Style(s.FontWeight(s.Bold), s.FontSize(12))
							if self.Format != "" {
								statusPill(self.Format, palTokens.baseAccent, palTokens.baseBg)
							}
						})
						a.mediaFieldRow(i18n.TArgs(titleKeys[side], self.Title), self.Title != other.Title)
						a.mediaFieldRow(i18n.TArgs(artistKeys[side], self.Artist), self.Artist != other.Artist)
						a.mediaFieldRow(i18n.TArgs(albumKeys[side], self.Album), self.Album != other.Album)
						a.mediaExtraRows(self, other)
					})
				}
			})
		})
	})
}

func mediaDiffCount(l, r media.Tags) int {
	diffs := 0
	for _, pair := range [][2]string{
		{l.Title, r.Title},
		{l.Artist, r.Artist},
		{l.Album, r.Album},
		{l.Year, r.Year},
		{l.Track, r.Track},
		{l.Genre, r.Genre},
		{l.Comment, r.Comment},
	} {
		if pair[0] != pair[1] {
			diffs++
		}
	}
	if l.HasPic != r.HasPic || l.PicSize != r.PicSize {
		diffs++
	}
	return diffs
}

func (a *workspaceState) mediaExtraRows(self, other media.Tags) {
	if self.Year != "" || other.Year != "" {
		a.mediaFieldRow(i18n.TArgs("media.year", self.Year), self.Year != other.Year)
	}
	if self.Track != "" || other.Track != "" {
		a.mediaFieldRow(i18n.TArgs("media.track", self.Track), self.Track != other.Track)
	}
	if self.Genre != "" || other.Genre != "" {
		a.mediaFieldRow(i18n.TArgs("media.genre", self.Genre), self.Genre != other.Genre)
	}
	if self.Comment != "" || other.Comment != "" {
		a.mediaFieldRow(i18n.TArgs("media.comment", self.Comment), self.Comment != other.Comment)
	}
	if self.HasPic || other.HasPic {
		coverText := i18n.T("media.noCover")
		if self.HasPic {
			coverText = i18n.TArgs("media.cover", self.PicSize)
		}
		a.mediaFieldRow(coverText, self.HasPic != other.HasPic || self.PicSize != other.PicSize)
	}
}

func (a *workspaceState) mediaFieldRow(text string, diff bool) {
	bg := palTokens.subtleSurface
	if diff {
		bg = palTokens.diffBg
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(6), s.Radius(5), s.Align(s.Center), s.Background(bg)).Children(func() {
		ui.Text(text).Style(s.Grow(1), s.FontSize(12))
		if diff {
			statusPill(i18n.T("dir.different"), palTokens.diffFg, palTokens.cardBg)
		}
	})
}
