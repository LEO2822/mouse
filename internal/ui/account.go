package ui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
	"mouse/internal/auth"
)

type config struct {
	Window                int               `json:",omitempty"`
	Efforts               map[string]string `json:",omitempty"`
	Provider, Model, Mode string
	Effort                string `json:",omitempty"`
}

type account struct {
	dir   string
	store auth.Store
	config
	history agent.History
	Limits  agent.Limits
}

func openAccount(root, dir string) (account, error) {
	a := account{dir: dir, store: auth.Store{Dir: root}}
	if err := os.MkdirAll(root, 0700); err != nil {
		return a, err
	}
	data, err := os.ReadFile(filepath.Join(root, "config.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return a, err
	}
	if err == nil {
		if err = json.Unmarshal(data, &a.config); err != nil {
			return a, err
		}
	}
	if a.Mode != agent.Auto {
		a.Mode = agent.Restricted
	}
	if a.Efforts == nil {
		a.Efforts = make(map[string]string)
	}
	if a.Effort != "" {
		a.rememberEffort(a.Effort)
	}
	a.history = agent.NewHistory(root, dir, a.Provider)
	return a, nil
}
func (a *account) rememberEffort(level string) {
	a.Effort = level
	key := a.Provider + "/" + a.Model
	if level == "" {
		delete(a.Efforts, key)
	} else {
		a.Efforts[key] = level
	}
}

func (a account) save() error {
	c := a.config
	if c.Mode == agent.Full {
		c.Mode = agent.Restricted
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return auth.Atomic(a.store.Dir, "config.json", data)
}
func (a account) provider() agent.Provider {
	return agent.Provider{
		Name: a.Provider, Model: a.Model, Effort: a.Effort, Store: a.store,
		Limits: a.Limits, Window: a.Window, PreviousTokens: a.history.ContextTokens(),
	}
}

func SavedProvider(root, dir string) (agent.Provider, error) {
	a, err := openAccount(root, dir)
	if err != nil {
		return agent.Provider{}, err
	}
	if a.Model == "" || (a.Provider != auth.Router && a.Provider != auth.Chat) {
		return agent.Provider{}, errors.New("select a provider and model in Mouse before using --run")
	}
	return a.provider(), nil
}

type catalog struct {
	name string
	list []agent.Model
	err  error
}

func (a account) connect(ctx context.Context, name, key string, login bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		defer cancel()
		result := catalog{name: name}
		if login {
			result.err = a.store.Login(ctx)
		}
		if result.err != nil {
			return result
		}
		save := key != ""
		if !save {
			key, result.err = a.store.Token(ctx, name)
			if errors.Is(result.err, auth.ErrLogin) && name == auth.Chat && !login {
				if result.err = a.store.Login(ctx); result.err == nil {
					key, result.err = a.store.Token(ctx, name)
				}
			}
			if result.err != nil {
				return result
			}
		}
		p := agent.Provider{Name: name, Store: a.store}
		result.list, result.err = p.Models(ctx, key)
		if result.err == nil && save {
			result.err = a.store.SaveKey(key)
		}
		return result
	}
}
