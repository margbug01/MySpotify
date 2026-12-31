package app

import (
	"cmp"
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// Only the Windows player has been tried with two protected streams at once.
var crossfadeHere = runtime.GOOS == "windows"

// openSettings goes to the settings page. The main window comes up first,
// for the menu's sake: its accelerators reach the app while it lies hidden.
func (a *app) openSettings() {
	a.showMain()
	a.open(route{page: pageSettings})
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	a.settings.applyAppearance()
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

// settingsPage is the settings, a page of the main window like the others.
// The theme and the palette are the window's, which view set.
func (a *app) settingsPage(c *ui.Context) {
	p := a.pal
	s := &a.settings

	// Tinted as the window the settings had to themselves, so their cards
	// stand from the page as they did there.
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("settings")).TrackScroll(&a.pageScroll).Grow(1).
		Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0).
		Background(p.sidebar).Gap(8).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		group := func(title string, rows func()) {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(p.muted).Margin(14, 4, 4, 4)
			ui.Column(c).Radius(12).Background(p.bg).Border(1, p.hairline).Dividers(1, p.hairline).Children(rows)
		}
		row := func(label, desc string, control func()) {
			ui.Row(c).Padding(12, 16).Gap(16).AlignItems(ui.Center).MinHeight(48).Children(func() {
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, label).FontSize(13.5).FontWeight(500)
					if desc != "" {
						ui.Text(c, desc).FontSize(12).TextColor(p.muted).LineHeight(1.4)
					}
				})
				control()
			})
		}

		group(l10n.T("账号"), func() {
			if a.cliRevokePending {
				row(l10n.T("允许 CLI 访问听歌数据"), l10n.T("CLI 仍可能读取之前的账号，请检查文件权限后重试撤权"), func() {
					if ui.Button(c.Key("cli-retry"), l10n.T("重试")).Clicked() {
						a.setCLIAccount("")
					}
				})
			}
			if a.profile == nil {
				row(l10n.T("未登录"), l10n.T("登录 Spotify 后才能听歌，免费账号也能完整播放"), func() {
					// In the main window already, which the login
					// window opens over.
					if ui.PrimaryButton(c.Key("login"), l10n.T("登录")).Clicked() {
						a.openLogin()
					}
				})
				return
			}
			prof := a.profile
			ui.Row(c).Padding(12, 16).Gap(12).AlignItems(ui.Center).Children(func() {
				a.profileAvatar(c, prof, 36)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, prof.Nickname).FontSize(13.5).FontWeight(600)
					ui.Text(c, cmp.Or(prof.Email, l10n.T("已登录 Spotify"))).FontSize(12).TextColor(p.muted)
				})
				if ui.Button(c.Key("logout"), l10n.T("退出登录")).Clicked() {
					a.signOut()
				}
			})
			if a.profile != nil && prof.UserID != "" && a.historyDir != "" {
				row(l10n.T("导出听歌数据"), l10n.T("将当前账号在本机的全部播放和操作记录保存为 JSONL 文件，包含 Spotify 账号 ID"), func() {
					if ui.Button(c.Key("export"), l10n.T("导出")).Disabled(a.exporting != nil).Clicked() {
						a.exportHistory()
					}
				})
				a.importRows(c, row)
				allowed := s.CLIAccount == prof.UserID
				row(l10n.T("允许 CLI 访问听歌数据"), l10n.T("允许本机程序通过命令行读取当前账号的播放和操作记录，关闭播放器后仍可读取"), func() {
					ui.Switch(c.Key("cli-history"), &allowed).Label(l10n.T("允许 CLI 访问听歌数据")).Disabled(s.path == "" || a.cliRevokePending).OnClick(func() {
						if allowed {
							a.setCLIAccount(prof.UserID)
						} else {
							a.setCLIAccount("")
						}
					})
				})
				if allowed && a.cliPath != "" {
					row(l10n.T("命令行工具路径"), a.cliPath, func() {
						if ui.Button(c.Key("cli-copy"), l10n.T("复制路径")).Clicked() {
							if copyText(a.cliPath) != nil {
								a.toast = l10n.T("复制路径失败")
							} else {
								a.toast = l10n.T("已复制路径")
							}
						}
					})
				}
			}
		})

		// Only on macOS, the one with a notch player.
		if a.notch != nil {
			group(l10n.T("刘海播放器"), func() {
				row(l10n.T("显示刘海播放器"), l10n.T("在屏幕顶部的刘海处显示迷你播放器，鼠标悬停即可展开"), func() {
					if ui.Switch(c.Key("notch"), &s.Notch).Label(l10n.T("显示刘海播放器")).Changed() {
						a.changed()
					}
				})
				row(l10n.T("播放时显示实时活动"), l10n.T("在刘海两侧显示封面与音频波形，可能遮挡刘海旁的菜单栏图标"), func() {
					if ui.Switch(c.Key("activity"), &s.NotchActivity).Label(l10n.T("播放时显示实时活动")).Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
				row(l10n.T("常驻宽度"), l10n.T("播放时刘海两侧伸出的宽度，调窄可以少挡一些菜单栏图标"), func() {
					wing := float64(a.notch.wing())
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprint(wing)).FontSize(12).FontFeatures("tnum").TextColor(p.muted).Width(44).TextAlign(ui.End)
						if ui.Slider(c.Key("notch-wing"), &wing, notchWingMin, notchWingMax).Width(140).Step(2).Label(l10n.T("常驻宽度")).Disabled(!s.Notch || !s.NotchActivity).Changed() {
							s.NotchWing = wing
							s.save()
							a.redraw()
						}
					})
				})
				row(l10n.T("展开宽度"), l10n.T("鼠标悬停展开后迷你播放器的宽度"), func() {
					width := float64(a.notch.openW())
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, fmt.Sprint(width)).FontSize(12).FontFeatures("tnum").TextColor(p.muted).Width(44).TextAlign(ui.End)
						if ui.Slider(c.Key("notch-width"), &width, notchOpenMin, notchOpenMax).Width(140).Step(10).Label(l10n.T("展开宽度")).Disabled(!s.Notch).Changed() {
							s.NotchWidth = width
							s.save()
							a.notch.preview()
						}
					})
				})
				row(l10n.T("在无刘海的屏幕上常驻显示"), l10n.T("关闭时，将鼠标移至屏幕顶部中央即可唤出，不会遮挡菜单栏"), func() {
					if ui.Switch(c.Key("virtual"), &s.NotchVirtual).Label(l10n.T("在无刘海的屏幕上常驻显示")).Disabled(!s.Notch).Changed() {
						a.changed()
					}
				})
			})
		}

		if deskHere {
			a.deskSettings(c, group, row)
		}

		group(l10n.T("外观"), func() {
			row(l10n.T("语言"), l10n.T("立即切换界面语言"), func() {
				labels := make([]string, len(languageOptions))
				tags := make([]string, len(languageOptions))
				for i, opt := range languageOptions {
					tags[i] = opt.tag
					if opt.label == "" {
						labels[i] = l10n.T("跟随系统")
					} else {
						labels[i] = opt.label
					}
				}
				chosen := labels[0]
				for i, tag := range tags {
					if tag == s.Language {
						chosen = labels[i]
					}
				}
				if ui.Select(c.Key("language"), &chosen, labels).Label(l10n.T("界面语言")).Width(160).Changed() {
					for i, label := range labels {
						if label == chosen {
							a.chooseLanguage(tags[i])
							break
						}
					}
				}
			})
			row(l10n.T("外观"), "", func() {
				modes := []string{"system", "light", "dark"}
				i := 0
				for k, m := range modes {
					if m == s.Appearance {
						i = k
					}
				}
				if segmented(c.Key("appearance"), &i, l10n.T("跟随系统"), l10n.T("浅色"), l10n.T("深色")) {
					s.Appearance = modes[i]
					s.Theme = ""
					a.changed()
				}
			})
			row(l10n.T("主题"), l10n.T("选择预设配色主题，或使用默认外观"), func() {
				labels := make([]string, 0, len(colorThemes)+1)
				ids := make([]string, 0, len(colorThemes)+1)
				labels = append(labels, l10n.T("默认"))
				ids = append(ids, "")
				chosen := labels[0]
				for _, th := range colorThemes {
					labels = append(labels, th.name)
					ids = append(ids, th.id)
					if th.id == s.Theme {
						chosen = th.name
					}
				}
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						for _, col := range []ui.Color{p.bg, p.sidebar, p.accent} {
							ui.Box(c).Size(12, 12).Radius(999).Background(col).Border(0.5, p.hairline)
						}
					})
					if ui.Select(c.Key("theme"), &chosen, labels).Label(l10n.T("主题")).Width(180).Changed() {
						for i, label := range labels {
							if label == chosen {
								s.Theme = ids[i]
								a.changed()
								break
							}
						}
					}
				})
			})
			row(l10n.T("播放页动画"), l10n.T("点击底部正在播放的歌曲时展开或收起的动画效果"), func() {
				labels := make([]string, len(npAnimOptions))
				chosen := l10n.T(npAnimOptions[0].label)
				cur := s.NPAnim
				if cur == "" {
					cur = npAnimGenie
				}
				for i, opt := range npAnimOptions {
					labels[i] = l10n.T(opt.label)
					if opt.id == cur {
						chosen = labels[i]
					}
				}
				if ui.Select(c.Key("np-anim"), &chosen, labels).Label(l10n.T("播放页动画")).Width(160).Changed() {
					for i, label := range labels {
						if label == chosen {
							id := npAnimOptions[i].id
							if id == npAnimGenie {
								id = ""
							}
							s.NPAnim = id
							a.changed()
							break
						}
					}
				}
			})
			row(l10n.T("动画速度"), "", func() {
				speeds := []string{"fast", "", "slow"}
				i := 1
				for k, sp := range speeds {
					if sp == s.NPAnimSpeed {
						i = k
					}
				}
				if s.NPAnim == npAnimNone {
					ui.Row(c).Opacity(0.4).Children(func() {
						ui.Text(c, l10n.T("关闭")).FontSize(13).TextColor(p.muted)
					})
					return
				}
				if segmented(c.Key("np-anim-speed"), &i, l10n.T("快"), l10n.T("正常"), l10n.T("慢")) {
					s.NPAnimSpeed = speeds[i]
					a.changed()
				}
			})
			zoomIn, zoomOut, zoomReset := zoomKeys()
			row(l10n.T("界面缩放"), fmt.Sprintf(l10n.T("跟随系统时，和系统的文本大小一样放大。窗口大小不变：变窄时侧边栏会收起，还放不下时会小一些，把窗口拉大就好。也可以按 %s 和 %s 缩放，按 %s 恢复跟随系统"), zoomIn, zoomOut, zoomReset), func() {
				labels := []string{l10n.T("跟随系统")}
				chosen := labels[0]
				for _, z := range zoomSteps {
					label := fmt.Sprintf("%.0f%%", z*100)
					labels = append(labels, label)
					if z == s.Zoom {
						chosen = label
					}
				}
				if ui.Select(c.Key("zoom"), &chosen, labels).Label(l10n.T("界面缩放")).Width(160).Changed() {
					z := 0.0
					if i := slices.Index(labels, chosen); i > 0 {
						z = zoomSteps[i-1]
					}
					a.setZoom(z)
				}
			})
			row(l10n.T("侧栏歌单视图"), "", func() {
				i := 0
				if s.MyPlaylistGrid {
					i = 1
				}
				if segmented(c.Key("my-playlist-grid"), &i, l10n.T("列表"), l10n.T("网格")) {
					s.MyPlaylistGrid = i == 1
					a.changed()
				}
			})
		})

		group(l10n.T("窗口"), func() {
			row(l10n.T("关闭窗口时退出"), l10n.T("关掉后音乐停止；不打开时，关闭窗口只是收起，音乐接着放"), func() {
				if ui.Switch(c.Key("quit-on-close"), &s.QuitOnClose).Label(l10n.T("关闭窗口时退出")).Changed() {
					a.changed()
				}
			})
		})

		group(l10n.T("全局快捷键"), func() {
			for _, act := range hotkeyActions {
				if act.id == "desk" && !deskHere {
					continue
				}
				desc := ""
				if a.hotkeyErr[act.id] {
					desc = l10n.T("被占用了，换一个")
				}
				row(l10n.T(act.label), desc, func() { a.hotkeyButton(c, act.id, l10n.T(act.label)) })
			}
		})
		ui.Text(c, fmt.Sprintf(l10n.T("快捷键说明"), hotkeyLabel("Ctrl"), hotkeyLabel("Alt"), hotkeyLabel("Super"))).
			FontSize(12).TextColor(p.muted).LineHeight(1.4).Margin(2, 4, 0, 4)

		group(l10n.T("网络"), func() {
			desc := l10n.T("留空跟随系统代理；可填 http、https 或 socks5 代理，如 127.0.0.1:7890") + l10n.T(webProxyNote)
			if a.proxyErr != "" {
				desc = a.proxyErr
			}
			row(l10n.T("代理"), desc, func() {
				in := ui.TextInput(c.Key("proxy"), &a.proxyText).Placeholder(l10n.T("跟随系统")).Label(l10n.T("代理地址")).Width(200).Error(a.proxyErr)
				// Set as Enter is pressed or the field is left, not as each
				// key is typed, a port half written.
				if in.Submitted() || a.proxyTyping && !in.Focused() {
					a.setProxy()
				}
				a.proxyTyping = in.Focused()
			})
			row(l10n.T("歌曲和图片不走代理"), l10n.T("歌曲、视频和图片直接从 Spotify 的 CDN 下载，省代理流量；登录和其他请求仍走代理。放不出来就关掉"), func() {
				if ui.Switch(c.Key("cdn-direct"), &s.CDNDirect).Label(l10n.T("歌曲和图片不走代理")).Changed() {
					a.applyProxy()
					a.changed()
				}
			})
		})

		group(l10n.T("实验性功能"), func() {
			row(l10n.T("进度条烟雾特效"), l10n.T("播放时进度条化作拖着烟雾的光点，随音乐起伏；会多用一些电量"), func() {
				if ui.Switch(c.Key("smoke"), &s.Smoke).Label(l10n.T("进度条烟雾特效")).Changed() {
					a.changed()
				}
			})
			row(l10n.T("烟雾背景"), l10n.T("播放页的背景化作封面色调的烟雾，缓缓升起，随低音起伏；仍在打磨，会多用一些电量"), func() {
				if ui.Switch(c.Key("fog"), &s.Fog).Label(l10n.T("烟雾背景")).Changed() {
					a.changed()
				}
			})
		})

		group(l10n.T("音质"), func() {
			row(l10n.T("高音质 (256k)"), l10n.T("需要 Premium。Spotify 不给某首歌授权时，这首歌自动改用 128k"), func() {
				if ui.Switch(c.Key("high-quality"), &s.HighQuality).Label(l10n.T("高音质 (256k)")).Changed() {
					spotify.SetHighQuality(s.HighQuality)
					a.changed()
				}
			})
		})

		if eqHere {
			group(l10n.T("音量标准化"), func() {
				row(l10n.T("音量标准化"), l10n.T("让每首歌听起来差不多响。第一次播放的歌边播边调，再播时一开始就调好"), func() {
					labels := make([]string, len(normalizeLevels))
					i := 0
					for k, l := range normalizeLevels {
						labels[k] = l10n.T(l.name)
						if l.key == s.Normalize {
							i = k
						}
					}
					if segmented(c.Key("normalize"), &i, labels...) {
						s.Normalize = normalizeLevels[i].key
						s.save()
						a.applyNormalize()
					}
				})
			})
			group(l10n.T("均衡器"), func() {
				row(l10n.T("均衡器"), l10n.T("调整各个频段的音量，每次最多增减 12 分贝"), func() {
					if ui.Switch(c.Key("eq"), &s.EQ).Label(l10n.T("均衡器")).Changed() {
						a.applyEqualizer()
						s.save()
					}
				})
				if s.EQ {
					chosen := eqPresetName(s.EQGains, s.EQSaved)
					row(l10n.T("预设"), "", func() {
						// One's own first.
						var labels []string
						for _, p := range s.EQSaved {
							labels = append(labels, p.Name)
						}
						for _, p := range eqPresets {
							labels = append(labels, l10n.T(p.name))
						}
						if chosen == l10n.T("自定义") {
							labels = append(labels, chosen)
						}
						if a.presetSelect(c.Key("eq-preset"), &chosen, labels) {
							for _, p := range eqPresets {
								if l10n.T(p.name) == chosen {
									s.EQGains = p.gains
								}
							}
							for _, p := range s.EQSaved {
								if p.Name == chosen {
									s.EQGains = p.Gains
								}
							}
							a.applyEqualizer()
							s.save()
						}
					})
					a.eqGraph(c)
					row(l10n.T("重置"), "", func() {
						if ui.Button(c.Key("eq-reset"), l10n.T("重置")).Clicked() {
							s.EQGains = [6]float64{}
							a.applyEqualizer()
							s.save()
						}
					})
					switch saved := slices.ContainsFunc(s.EQSaved, func(p savedEQ) bool { return p.Name == chosen }); {
					case chosen == l10n.T("自定义"):
						row(l10n.T("保存为预设"), l10n.T("给现在的曲线起个名字，以后在预设里选"), func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								in := ui.TextInput(c.Key("eq-name"), &a.eqName).Placeholder(l10n.T("预设名称")).Label(l10n.T("预设名称")).Width(160)
								name := strings.TrimSpace(a.eqName)
								save := ui.Button(c.Key("eq-save"), l10n.T("保存")).Disabled(eqNameTaken(name))
								if (save.Clicked() || in.Submitted()) && !eqNameTaken(name) {
									s.saveEQ(name)
									a.eqName = ""
									s.save()
								}
							})
						})
					case saved:
						row(l10n.T("删除预设"), "", func() {
							if ui.Button(c.Key("eq-delete"), l10n.T("删除")).Clicked() {
								s.EQSaved = slices.DeleteFunc(s.EQSaved, func(p savedEQ) bool { return p.Name == chosen })
								s.save()
							}
						})
					}
				}
			})
		}

		if crossfadeHere {
			group(l10n.T("播放选项"), func() {
				row(l10n.T("歌曲之间淡入淡出"), l10n.T("一首歌快结束时与下一首重叠；同一专辑里相连的歌不会重叠"), func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, crossfadeLabel(s.Crossfade)).FontSize(12).FontFeatures("tnum").TextColor(p.muted).Width(44).TextAlign(ui.End)
						if ui.Slider(c.Key("crossfade"), &s.Crossfade, 0, 12).Width(140).Step(1).Label(l10n.T("歌曲之间淡入淡出")).Changed() {
							a.pl.SetCrossfade(s.Crossfade)
							a.changed()
						}
					})
				})
			})
		}

		group(l10n.T("缓存"), func() {
			row(l10n.T("歌曲缓存"), l10n.T("听过的歌曲（加密的）保存在本机，再次播放更快、不耗流量，但仍要联网授权；")+a.cacheUsage(), func() {
				labels := make([]string, len(cacheLimits))
				chosen := l10n.T(cacheLimits[2].label)
				for i, l := range cacheLimits {
					labels[i] = l10n.T(l.label)
					if l.mb == s.CacheMB {
						chosen = l10n.T(l.label)
					}
				}
				if ui.Select(c.Key("cache"), &chosen, labels).Label(l10n.T("歌曲缓存")).Width(150).Changed() {
					for _, l := range cacheLimits {
						if l10n.T(l.label) == chosen {
							s.CacheMB = l.mb
						}
					}
					s.save()
					a.applyCacheLimit()
				}
			})
			if cache := a.partCache(); cache != nil {
				row(l10n.T("缓存位置"), cmp.Or(a.cacheDirErr, cache.Dir()), func() {
					if s.CacheDir != "" && ui.Button(c.Key("cache-dir-default"), l10n.T("恢复默认")).Clicked() {
						a.moveCache("")
					}
					if ui.Button(c.Key("cache-dir"), l10n.T("更改…")).Clicked() {
						a.chooseCacheDir()
					}
				})
			}
			row(l10n.T("清除缓存"), l10n.T("删除保存在本机的全部歌曲"), func() {
				if ui.Button(c.Key("clear-cache"), l10n.T("清除")).Disabled(a.cacheUsed <= 0).Clicked() {
					a.clearCache()
				}
			})
			row(l10n.T("清除听歌统计"), l10n.T("删除所有账号的本机播放，保留操作和导入批次"), func() {
				if ui.Button(c.Key("clear-plays"), l10n.T("清除")).Clicked() {
					a.forgetPlays()
				}
			})
		})

		group(l10n.T("关于"), func() { a.aboutRows(c, row) })
	})
}
