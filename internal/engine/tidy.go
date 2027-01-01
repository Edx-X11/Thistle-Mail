package engine

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Edx-X11/Thistle-Mail/internal/imap"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"github.com/Edx-X11/Thistle-Mail/internal/old"
)

// Sender is everyone who fills a folder, with what they sent, so it can be cleared in one go.
type Sender struct {
	Email  string    `json:"email"`
	Name   string    `json:"name"`
	Count  int       `json:"count"`
	Unread int       `json:"unread"`
	Size   int64     `json:"size"`
	Last   time.Time `json:"last"`
	Leave  uint32    `json:"leave,omitempty"` // the newest message that says how to unsubscribe
	UIDs   []uint32  `json:"uids"`            // newest last, without the starred ones
	Kept   int       `json:"kept,omitempty"`  // how many are starred
}

const sendersMost = 10000

// Senders counts a folder by who wrote. It looks at the newest 10,000 messages and says whether there were more.
func (e *Engine) Senders(id, folder string) (out []*Sender, more bool, err error) {
	err = e.with(id, folder, false, func(c *imap.Client) error {
		out, more = []*Sender{}, false
		us, _, err := c.Find(imap.Query{})
		if err != nil {
			return err
		}
		sort.Slice(us, func(i, j int) bool { return us[i] < us[j] })
		if len(us) > sendersMost {
			us, more = us[len(us)-sendersMost:], true
		}
		by := map[string]*Sender{}
		err = each(us, func(us []uint32) error {
			its, err := c.Fetch(imap.Set(us), "(UID FLAGS INTERNALDATE RFC822.SIZE BODY.PEEK[HEADER.FIELDS (FROM LIST-UNSUBSCRIBE)])", true)
			if err != nil {
				return err
			}
			sort.Slice(its, func(i, j int) bool { return its[i].UID < its[j].UID })
			for _, it := range its {
				raw, ok := it.Body["HEADER"]
				if it.UID == 0 || !ok {
					continue
				}
				h, _ := mime.Split([]byte(raw))
				from := mime.Addresses(h.Get("From"))
				if len(from) == 0 || from[0].Email == "" {
					continue
				}
				k := strings.ToLower(from[0].Email)
				s := by[k]
				if s == nil {
					s = &Sender{Email: k, UIDs: []uint32{}}
					by[k] = s
					out = append(out, s)
				}
				if from[0].Name != "" {
					s.Name = from[0].Name
				}
				s.Count++
				s.Size += int64(it.Size)
				if it.Date.After(s.Last) {
					s.Last = it.Date
				}
				if h.Get("List-Unsubscribe") != "" {
					s.Leave = it.UID
				}
				var x Head
				flags(&x, it.Flags)
				if !x.Seen {
					s.Unread++
				}
				if x.Starred {
					s.Kept++
				} else {
					s.UIDs = append(s.UIDs, it.UID)
				}
			}
			return nil
		})
		return err
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Email < out[j].Email
	})
	return out, more, err
}

var again = regexp.MustCompile(`(?i)^\s*((re|aw|antw|sv|vs|odp|r|ref|rif)(\[\d+\])?\s*:\s*)+`)

func bare(subject string) string {
	return strings.ToLower(strings.Join(strings.Fields(again.ReplaceAllString(subject, "")), " "))
}

// automatic says which of these no person wrote: out-of-office replies, and notices that something couldn't be delivered.
func automatic(c *imap.Client, hs []*Head) (map[uint32]bool, error) {
	var us []uint32
	for _, h := range hs {
		us = append(us, h.UID)
	}
	its, err := c.Fetch(imap.Set(us), "(UID BODY.PEEK[HEADER.FIELDS (AUTO-SUBMITTED X-AUTOREPLY X-AUTORESPOND PRECEDENCE RETURN-PATH)])", true)
	out := map[uint32]bool{}
	for _, it := range its {
		h, _ := mime.Split([]byte(it.Body["HEADER"]))
		how := strings.ToLower(strings.TrimSpace(h.Get("Auto-Submitted")))
		out[it.UID] = how != "" && !strings.HasPrefix(how, "no") || h.Get("X-Autoreply") != "" || h.Get("X-Autorespond") != "" ||
			strings.EqualFold(strings.TrimSpace(h.Get("Precedence")), "auto_reply") || strings.TrimSpace(h.Get("Return-Path")) == "<>"
	}
	return out, err
}

// Replied finds an answer to a message that was sent. Some servers give what you send another ID, so an answer with the
// same subject from someone it went to counts too.
func (e *Engine) Replied(id, msg string, to []string, subject string, since time.Time) (*Head, error) {
	a, err := e.account(id)
	if err != nil {
		return nil, err
	}
	own := map[string]bool{strings.ToLower(a.Email): true}
	for _, o := range a.Others {
		own[strings.ToLower(o.Email)] = true
	}
	places := []string{"INBOX"}
	if all := e.role(id, "all"); all != "" {
		places = []string{all}
	} else if x := e.role(id, "archive"); x != "" {
		places = append(places, x)
	}
	var best *Head
	for _, f := range places {
		err := e.with(id, f, false, func(c *imap.Client) error {
			us, err := c.Answers(msg)
			if err != nil {
				return err
			}
			sure := len(us)
			for _, t := range to[:old.Min(len(to), 10)] {
				if strings.ContainsAny(t, "\" \r\n") {
					continue
				}
				more, _, err := c.Find(imap.ParseQuery("from:"+t+" after:"+since.AddDate(0, 0, -1).Format("2006-01-02"), time.Now()))
				if err != nil {
					return err
				}
				us = append(us, more[old.Max(0, len(more)-50):]...)
			}
			if len(us) == 0 {
				return nil
			}
			hs, err := e.heads(c, id, f, us)
			if err != nil {
				return err
			}
			ids := map[uint32]bool{}
			for _, u := range us[:sure] {
				ids[u] = true
			}
			var found []*Head
			for _, h := range hs {
				if own[strings.ToLower(h.From.Email)] || h.Date.Before(since.Add(-time.Minute)) || !ids[h.UID] && (bare(h.Subject) != bare(subject) || bare(subject) == "") {
					continue
				}
				found = append(found, h)
			}
			if len(found) == 0 {
				return nil
			}
			robots, err := automatic(c, found)
			for _, h := range found {
				if !robots[h.UID] && (best == nil || h.Date.Before(best.Date)) {
					best = h
				}
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		if best != nil {
			break
		}
	}
	return best, nil
}
