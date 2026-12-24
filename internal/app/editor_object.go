package app

import (
	"slices"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The object storage page's fields, for the errors of its own.
const (
	fieldEndpoint editorField = fieldDB + 1 + iota
	fieldBucket
	fieldAccessKey
	fieldLocalPath
)

// objectPage is the editor's page of an object storage: which storage it
// is, where it is, the credential, and the folder it opens on.
func (a *App) objectPage(ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	p := config.ObjectProviderOf(ed.objectProvider)
	kind := p.KindOf()
	ui.Form(func() {
		ui.Fieldset(locales.SectionGeneral(), func() {
			ui.Field(locales.FieldName(), func() {
				input(textInput(&ed.name).Placeholder(locales.FieldNamePlaceholder()).Element)
			})
			ui.Field(locales.FieldObjectProvider(), func() {
				names := make([]string, len(config.ObjectProviders))
				chosen := names[0]
				for i, prov := range config.ObjectProviders {
					names[i] = objectProviderName(prov)
					if prov.ID == p.ID {
						chosen = names[i]
					}
				}
				selectInput(&chosen, names).Style(s.Width(220)).OnChange(func() {
					defer touch()

					for _, prov := range config.ObjectProviders {
						if objectProviderName(prov) == chosen {
							ed.setObjectProvider(prov)
						}
					}
				})
			})
			switch kind {
			case config.ObjectKindLocal:
				ui.Field(locales.FieldLocalPath(), func() {
					input(autoFocusOnce(textInput(&ed.localPath).Placeholder(locales.FieldLocalPathHint())).Element)
				}).Error(errs[fieldLocalPath])
			case config.ObjectKindWebDAV:
				ui.Field(locales.FieldEndpoint(), func() {
					input(autoFocusOnce(textInput(&ed.endpoint).Placeholder("https://example.com/dav")).Element)
				}).Error(errs[fieldEndpoint])
				ui.Field(locales.FieldStorageUser(), func() {
					input(textInput(&ed.accessKey).Element)
				})
				a.passwordField(ed, "password", locales.FieldPassword(), &ed.password, input)
				ui.Field("", func() {
					checkbox(&ed.tlsInsecure, locales.ObjectTLSInsecure())
				}).Description(locales.ObjectTLSInsecureHint())
				a.rememberField(&ed.remember, false)
			case config.ObjectKindFTP:
				ui.Field(locales.FieldEndpoint(), func() {
					input(autoFocusOnce(textInput(&ed.endpoint).Placeholder("127.0.0.1:21")).Element)
				}).Error(errs[fieldEndpoint])
				ui.Field(locales.FieldStorageUser(), func() {
					input(textInput(&ed.accessKey).Placeholder("anonymous").Element)
				})
				a.passwordField(ed, "password", locales.FieldPassword(), &ed.password, input)
				a.rememberField(&ed.remember, false)
			case config.ObjectKindSMB:
				ui.Field(locales.FieldEndpoint(), func() {
					input(autoFocusOnce(textInput(&ed.endpoint).Placeholder("127.0.0.1")).Element)
				}).Error(errs[fieldEndpoint])
				ui.Field(locales.FieldSMBShare(), func() {
					input(textInput(&ed.bucket).Placeholder("share").Element)
				}).Error(errs[fieldBucket])
				ui.Field(locales.FieldStorageUser(), func() {
					input(textInput(&ed.accessKey).Placeholder(`DOMAIN\user`).Element)
				})
				a.passwordField(ed, "password", locales.FieldPassword(), &ed.password, input)
				a.rememberField(&ed.remember, false)
			case config.ObjectKindNFS:
				ui.Field(locales.FieldEndpoint(), func() {
					input(autoFocusOnce(textInput(&ed.endpoint).Placeholder("127.0.0.1:111")).Element)
				}).Error(errs[fieldEndpoint])
				ui.Field(locales.FieldNFSExport(), func() {
					input(textInput(&ed.bucket).Placeholder("/data").Element)
				}).Error(errs[fieldBucket])
			default:
				ui.Field(locales.FieldEndpoint(), func() {
					input(autoFocusOnce(textInput(&ed.endpoint).Placeholder("s3.amazonaws.com")).Element)
				}).Error(errs[fieldEndpoint])
				if p.S3 {
					region := ui.Field(locales.FieldRegion(), func() {
						// The regions the cloud serves, as a list; a region
						// it does not list is typed, from the last item.
						if len(p.Regions) == 0 || ed.regionCustom {
							input(textInput(&ed.region).Style(s.Width(180)))
							return
						}
						names := append(slices.Clone(p.Regions), locales.ObjectRegionCustom())
						chosen := ed.region
						if chosen == "" {
							chosen = p.Regions[0]
						}
						selectInput(&chosen, names).Style(s.Width(220)).OnChange(func() {
							defer touch()

							if chosen == locales.ObjectRegionCustom() {
								ed.regionCustom = true
								return
							}
							ed.region = chosen
							if ep := p.EndpointForRegion(chosen); ep != "" {
								ed.endpoint = ep
							}
						})
					})
					// A server of one's own has no regions of the clouds':
					// its "region" is only what the request is signed with.
					if p.IsSelfHosted() {
						region.Description(locales.ObjectRegionSelfHosted())
					}
					ui.Field(locales.FieldBucket(), func() {
						input(textInput(&ed.bucket).Placeholder("my-bucket").Element)
					}).Error(errs[fieldBucket])
					checkbox(&ed.pathStyle, locales.ObjectPathStyle())
				} else {
					ui.Field(locales.FieldBucket(), func() {
						input(textInput(&ed.bucket).Placeholder(locales.FieldContainerPlaceholder()).Element)
					}).Error(errs[fieldBucket])
				}
				ui.Field(locales.FieldAccessKey(), func() {
					input(textInput(&ed.accessKey).Element)
				}).Error(errs[fieldAccessKey])
				a.passwordField(ed, "password", locales.FieldSecretKey(), &ed.password, input)
				a.rememberField(&ed.remember, false)
			}
			ui.Field(locales.FieldObjectRoot(), func() {
				input(textInput(&ed.objectRoot).Placeholder(locales.FieldObjectRootHint()).Element)
			})
			ui.Field(locales.FieldNotes(), func() {
				textArea(&ed.notes).Lines(2, 4).Placeholder("")
			})
		})
	})
}

// objectProviderName is the storage's name in the app's language: the
// clouds keep theirs, and a directory's says what it is.
func objectProviderName(p config.ObjectProvider) string {
	if p.Local {
		return locales.ObjectProviderLocal()
	}
	return p.Name
}

// setObjectProvider puts the provider's endpoint into the fields, and its
// path style, as the editor chooses it.
func (ed *connEditor) setObjectProvider(p config.ObjectProvider) {
	if ed.objectProvider == p.ID {
		return
	}
	ed.objectProvider = p.ID
	ed.endpoint, ed.region = p.Endpoint, p.Region
	if ed.region == "" && len(p.Regions) > 0 {
		ed.region = p.Regions[0]
	}
	ed.regionCustom = !slices.Contains(p.Regions, ed.region)
	ed.pathStyle = p.PathStyle
}

// objectProblems are what is wrong with the page's fields: where the
// storage is, and what the app needs to reach it.
func (ed *connEditor) objectProblems(errs map[editorField]string) {
	p := config.ObjectProviderOf(ed.objectProvider)
	switch p.KindOf() {
	case config.ObjectKindLocal:
		if strings.TrimSpace(ed.localPath) == "" {
			errs[fieldLocalPath] = locales.ErrObjectLocalRequired()
		}
	case config.ObjectKindWebDAV, config.ObjectKindFTP, config.ObjectKindNFS:
		if strings.TrimSpace(ed.endpoint) == "" {
			errs[fieldEndpoint] = locales.ErrObjectEndpointRequired()
		}
		if p.KindOf() == config.ObjectKindNFS && strings.TrimSpace(ed.bucket) == "" {
			errs[fieldBucket] = locales.ErrNFSExportRequired()
		}
	case config.ObjectKindSMB:
		if strings.TrimSpace(ed.endpoint) == "" {
			errs[fieldEndpoint] = locales.ErrObjectEndpointRequired()
		}
		if strings.TrimSpace(ed.bucket) == "" {
			errs[fieldBucket] = locales.ErrSMBShareRequired()
		}
	default:
		if strings.TrimSpace(ed.endpoint) == "" {
			errs[fieldEndpoint] = locales.ErrObjectEndpointRequired()
		}
		if strings.TrimSpace(ed.bucket) == "" {
			errs[fieldBucket] = locales.ErrObjectBucketRequired()
		}
		if strings.TrimSpace(ed.accessKey) == "" {
			errs[fieldAccessKey] = locales.ErrObjectKeyRequired()
		}
	}
}

// saveObject saves the page into h: its protocol, the storage's fields,
// and the secret key, which the credential store keeps as any password.
func (a *App) saveObject(h *config.Host, ed *connEditor) {
	p := config.ObjectProviderOf(ed.objectProvider)
	kind := p.KindOf()
	h.Protocol = config.ProtocolObject
	h.Redis, h.Serial, h.ADB, h.RDP, h.VNC, h.WSL = nil, nil, nil, nil, nil, nil
	h.Name, h.Notes = strings.TrimSpace(ed.name), ed.notes
	h.Addr, h.Port, h.User, h.KeyPath = "", 0, "", ""
	h.Auth = config.AuthPassword
	h.NoMonitor = true
	h.Redis, h.Proxy, h.Tunnels = nil, nil, nil
	if h.Name == "" {
		switch {
		case kind == config.ObjectKindLocal:
			h.Name = strings.TrimSpace(ed.localPath)
		case strings.TrimSpace(ed.bucket) != "":
			h.Name = strings.TrimSpace(ed.bucket)
		default:
			h.Name = strings.TrimSpace(ed.endpoint)
		}
	}
	if h.Object == nil {
		h.Object = &config.ObjectSettings{}
	}
	h.Object.Provider = p.ID
	h.Object.PathStyle = ed.pathStyle && p.S3
	h.Object.Insecure = strings.HasPrefix(strings.TrimSpace(ed.endpoint), "http://")
	h.Object.Endpoint, h.Object.Region, h.Object.Bucket, h.Object.AccessKey = "", "", "", ""
	h.Object.LocalPath = ""
	switch kind {
	case config.ObjectKindLocal:
		h.Object.LocalPath = strings.TrimSpace(ed.localPath)
	case config.ObjectKindWebDAV:
		h.Object.Endpoint = strings.TrimSpace(ed.endpoint)
		h.Object.AccessKey = strings.TrimSpace(ed.accessKey)
	case config.ObjectKindFTP:
		h.Object.Endpoint = strings.TrimSpace(ed.endpoint)
		h.Object.AccessKey = strings.TrimSpace(ed.accessKey)
	case config.ObjectKindSMB:
		h.Object.Endpoint = strings.TrimSpace(ed.endpoint)
		h.Object.Bucket = strings.TrimSpace(ed.bucket)
		h.Object.AccessKey = strings.TrimSpace(ed.accessKey)
	case config.ObjectKindNFS:
		h.Object.Endpoint = strings.TrimSpace(ed.endpoint)
		h.Object.Bucket = strings.TrimSpace(ed.bucket)
	default:
		h.Object.Endpoint = strings.TrimSpace(ed.endpoint)
		h.Object.Region = strings.TrimSpace(ed.region)
		h.Object.Bucket = strings.TrimSpace(ed.bucket)
		h.Object.AccessKey = strings.TrimSpace(ed.accessKey)
	}
	h.Object.TLSInsecure = kind == config.ObjectKindWebDAV && ed.tlsInsecure
	h.Object.Root = strings.Trim(strings.TrimSpace(ed.objectRoot), "/")
	a.keepLogin(h, ed.password, ed.remember, ed.readingSecret)
}
