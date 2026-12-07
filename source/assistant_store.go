package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type assistantMessage struct {
	AttachmentKey string         `json:"attachmentKey,omitempty"`
	Attachments   []string       `json:"attachments,omitempty"`
	ID            string         `json:"id"`
	Role          string         `json:"role"`
	Text          string         `json:"text"`
	At            string         `json:"at"`
	Settings      map[string]any `json:"settings,omitempty"`
}
type assistantConversation struct {
	ScopedWork     bool                `json:"scopedWork,omitempty"`
	PluginRevision string              `json:"pluginRevision,omitempty"`
	Resources      []assistantResource `json:"resources,omitempty"`
	Status         string              `json:"status,omitempty"`
	ID             string              `json:"id"`
	Owner          int                 `json:"owner"`
	Mode           string              `json:"mode"`
	Team           int                 `json:"team"`
	Title          string              `json:"title"`
	Thread         string              `json:"thread,omitempty"`
	Messages       []assistantMessage  `json:"messages"`
	Proposals      []assistantProposal `json:"proposals"`
	Updated        string              `json:"updated"`
	Trashed        bool                `json:"trashed,omitempty"`
	Archived       bool                `json:"archived,omitempty"`
}
type assistantProposal struct {
	MessageID  string                  `json:"messageId,omitempty"`
	CreatedAt  string                  `json:"createdAt,omitempty"`
	ResultPath string                  `json:"resultPath,omitempty"`
	ResolvedAt string                  `json:"resolvedAt,omitempty"`
	Outcome    string                  `json:"outcome,omitempty"`
	Issue      *assistantProposalIssue `json:"issue,omitempty"`
	ID         string                  `json:"id"`
	Preview    string                  `json:"preview,omitempty"`
	Summary    string                  `json:"summary"`
	RunID      int                     `json:"runId,omitempty"`
	Base       string                  `json:"base,omitempty"`
	Candidate  map[string]any          `json:"candidate,omitempty"`
	Before     map[string]any          `json:"before,omitempty"`
	Method     string                  `json:"method,omitempty"`
	Path       string                  `json:"path,omitempty"`
	Body       any                     `json:"body,omitempty"`
	Applied    bool                    `json:"applied"`
}
type assistantHub struct {
	models     map[[2]int]assistantModelCache
	configBusy map[int]bool
	mu         sync.Mutex
	db         *nativeSQLite
	clients    map[int]*assistantClient
	active     map[int]*assistantJob
	slots      chan struct{}
}

func assistantID() string { b := make([]byte, 16); _, _ = rand.Read(b); return hex.EncodeToString(b) }
func (a *App) assistantHub() (*assistantHub, error) {
	a.assistantMu.Lock()
	defer a.assistantMu.Unlock()
	if a.assistant != nil {
		return a.assistant, nil
	}
	db, err := sqliteOpen(filepath.Join(a.store.DataDir(), "assistant.db"))
	if err != nil {
		return nil, err
	}
	if err = db.exec(`PRAGMA journal_mode=WAL; CREATE TABLE IF NOT EXISTS assistant_data(k TEXT PRIMARY KEY, payload BLOB NOT NULL)`); err != nil {
		db.close()
		return nil, err
	}
	a.assistant = &assistantHub{db: db, clients: map[int]*assistantClient{}, active: map[int]*assistantJob{}, slots: make(chan struct{}, 2)}
	return a.assistant, nil
}
func (h *assistantHub) load(key string, v any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	st, err := h.db.prepare("SELECT payload FROM assistant_data WHERE k=" + sqlQuote(key))
	if err != nil {
		return err
	}
	defer st.close()
	ok, err := st.step()
	if err != nil {
		return err
	}
	if !ok {
		return os.ErrNotExist
	}
	raw := st.columnValue(0)
	b, ok := raw.([]byte)
	if !ok {
		return errors.New("invalid assistant record")
	}
	return json.Unmarshal(b, v)
}
func (h *assistantHub) save(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st, err := h.db.prepare("INSERT OR REPLACE INTO assistant_data(k,payload) VALUES(" + sqlQuote(key) + ",?)")
	if err != nil {
		return err
	}
	defer st.close()
	if err = st.bindBlob(1, b); err != nil {
		return err
	}
	_, err = st.step()
	return err
}
func assistantKey(uid int, id string) string { return fmt.Sprintf("user/%d/chat/%s", uid, id) }
func (a *App) assistantConversation(u *User, id string) (*assistantConversation, error) {
	if len(id) != 32 {
		return nil, errors.New("گفتگو پیدا نشد")
	}
	h, err := a.assistantHub()
	if err != nil {
		return nil, err
	}
	var c assistantConversation
	if err = h.load(assistantKey(u.ID, id), &c); err != nil {
		return nil, err
	}
	if c.Owner != u.ID || c.Mode != u.WorkspaceMode || c.Team != u.WorkspaceTeamID {
		return nil, errors.New("گفتگو در فضای کاری فعلی موجود نیست")
	}
	if u.WorkspaceMode == "team" && !a.userTeamAccess(u, u.WorkspaceTeamID) {
		return nil, errors.New("دسترسی گفتگو لغو شده است")
	}
	return &c, nil
}
func (h *assistantHub) saveConversation(c *assistantConversation) error {
	c.Updated = time.Now().UTC().Format(time.RFC3339)
	projection := *c
	projection.Proposals = make([]assistantProposal, len(c.Proposals))
	for i, p := range c.Proposals {
		if p.Candidate != nil || p.Body != nil {
			if err := h.save(fmt.Sprintf("user/%d/proposal/%s", c.Owner, p.ID), p); err != nil {
				return err
			}
		}
		p.Body = nil
		p.Before = nil
		p.Candidate = nil
		projection.Proposals[i] = p
	}
	return h.save(assistantKey(c.Owner, c.ID), &projection)
}
func (h *assistantHub) list(u *User, views ...string) ([]assistantConversation, error) {
	view := ""
	if len(views) > 0 {
		view = views[0]
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	st, err := h.db.prepare("SELECT payload FROM assistant_data WHERE k LIKE " + sqlQuote(fmt.Sprintf("user/%d/chat/%%", u.ID)) + " ORDER BY rowid DESC")
	if err != nil {
		return nil, err
	}
	defer st.close()
	out := []assistantConversation{}
	for {
		ok, e := st.step()
		if e != nil {
			return nil, e
		}
		if !ok {
			break
		}
		b, _ := st.columnValue(0).([]byte)
		var c assistantConversation
		if json.Unmarshal(b, &c) == nil && c.Mode == u.WorkspaceMode && c.Team == u.WorkspaceTeamID && ((view == "trash" && c.Trashed) || (!c.Trashed && c.Archived == (view == "archive") && view != "trash")) {
			c.Messages = nil
			c.Proposals = nil
			out = append(out, c)
			if len(out) >= 200 {
				break
			}
		}
	}
	return out, nil
}
