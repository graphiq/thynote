package app

import "thynote/internal/localai"

// LocalAPI manages local models. Download progress arrives as
// "localai:pull" events.
type LocalAPI struct{ a *App }

func (l *LocalAPI) Status() localai.Status { return l.a.local.Status(l.a.ctx) }

func (l *LocalAPI) Installed() ([]localai.Model, error) { return l.a.local.Installed(l.a.ctx) }

func (l *LocalAPI) Running() ([]localai.Loaded, error) { return l.a.local.Running(l.a.ctx) }

func (l *LocalAPI) Catalog() []localai.Suggestion { return localai.Catalog }

func (l *LocalAPI) Pull(name string)       { l.a.local.Pull(name) }
func (l *LocalAPI) CancelPull(name string) { l.a.local.CancelPull(name) }

func (l *LocalAPI) Unload(name string) error { return l.a.local.Unload(l.a.ctx, name) }

func (l *LocalAPI) Delete(name string) error { return l.a.local.Delete(l.a.ctx, name) }

func (l *LocalAPI) Start() error {
	if err := l.a.local.Ensure(l.a.ctx); err != nil {
		return err
	}
	go l.a.indexer.Reload(l.a.ctx)
	return nil
}

func (l *LocalAPI) Stop() error { return l.a.local.Stop(l.a.ctx) }
