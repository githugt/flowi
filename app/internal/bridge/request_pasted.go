// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/lib/model"
)

// A password or token pasted with a command is held in memory, and the request reads it as {{secret.name}}. These are
// the words and actions of the offer to save it, and of the question a send asks first.

// PastedView is what the request's screen says about the values it reads that are not saved.
type PastedView struct {
	Names []string `json:"names"` // the secrets held in memory
	Env   string   `json:"env"`   // "" when no environment is selected: saving names one first
	Offer string   `json:"offer"` // the bar's words; "" once "Not now" was chosen
	Save  string   `json:"save"`  // the bar's button
	Other string   `json:"other"` // the saved secret that could be read instead; "" for none
	Ask   string   `json:"ask"`   // the title of the question a send asks; "" when it does not
	Held  string   `json:"held"`  // what stays on screen once the offer is closed: the values are held, not saved
}

func (s *RequestService) pastedView(o *openRequest) *PastedView {
	p := s.app.pasted
	cur := o.req.Current()
	names := p.Held(cur)
	if len(names) == 0 {
		return nil
	}
	env := s.app.workspace.SelectedEnv()
	v := &PastedView{Names: names, Env: env, Save: "Save as secret"}
	if offer := p.Offer(cur); len(offer) > 0 {
		v.Offer = offerWords(offer, env)
		if len(offer) > 1 {
			v.Save = "Save as secrets"
		}
		if other := p.Saved(offer[0]); other != "" {
			v.Offer = env + " already has a secret " + other + ". The pasted value is kept as " + offer[0] + "."
			v.Other, v.Save = other, "Save as "+offer[0]
		}
	} else {
		v.Held = heldWords(names)
	}
	if o.askPasted {
		if unasked := p.Unasked(cur); len(unasked) > 0 {
			v.Ask = joinNames(unasked) + notSaved(len(unasked))
		}
	}
	return v
}

func offerWords(names []string, env string) string {
	in := ""
	if env != "" {
		in = " in " + env
	}
	if len(names) == 1 {
		word := vm.PastedWords(names[0])
		article := "a "
		if strings.HasPrefix(word, "API") {
			article = "an "
		}
		return "This looks like " + article + word + ". Save it as a secret" + in + "?"
	}
	return "These look like credentials: " + joinNames(names) + ". Save them as secrets" + in + "?"
}

// heldWords says where a pasted value is once the offer to save it was closed. Before: nothing did, and the request
// looked like it read a value that was not there.
func heldWords(names []string) string {
	verb := "is"
	if len(names) > 1 {
		verb = "are"
	}
	return joinNames(names) + " " + verb + " held until Flowi closes, and " + verb + " not saved."
}

func notSaved(n int) string {
	if n == 1 {
		return " is not saved yet"
	}
	return " are not saved yet"
}

// joinNames is "a", "a and b" or "a, b and c".
func joinNames(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// SavePasted saves the request's held values as secrets of the selected environment; newEnv names the one to make
// when none is selected. With send, the request is sent once they are saved.
func (s *RequestService) SavePasted(node, newEnv string, send bool) {
	s.with(node, func(o *openRequest) {
		o.askPasted = false
		names := s.app.pasted.Held(o.req.Current())
		s.app.pasted.Save(names, newEnv, func(env string, err error) {
			if err != nil {
				s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)})
				return
			}
			what := "the secret " + names[0]
			if len(names) > 1 {
				what = "the secrets " + joinNames(names)
			}
			s.app.emit("notice", Notice{Level: "info", Text: "Saved as " + what + " in " + env + ". It is not written to the request."})
			if send {
				s.send(o, o.askHooks)
			}
		})
	})
}

// SendWithoutSaving sends with the held values, which stay in memory until Flowi closes, and does not ask again.
func (s *RequestService) SendWithoutSaving(node string) {
	s.with(node, func(o *openRequest) {
		o.askPasted = false
		s.app.pasted.SendAnyway(s.app.pasted.Held(o.req.Current()))
		s.send(o, o.askHooks)
	})
}

// CancelPastedSend closes the question without sending.
func (s *RequestService) CancelPastedSend(node string) {
	s.with(node, func(o *openRequest) {
		o.askPasted = false
		s.publish(node, o)
	})
}

// DismissPasted closes the offer to save. A send still asks.
func (s *RequestService) DismissPasted(node string) {
	s.with(node, func(o *openRequest) { s.app.pasted.NotNow(s.app.pasted.Offer(o.req.Current())) })
}

// UseSavedSecret makes the request read the secret already saved instead of the pasted value.
func (s *RequestService) UseSavedSecret(node string) {
	s.with(node, func(o *openRequest) {
		for _, name := range slices.Clone(s.app.pasted.Offer(o.req.Current())) {
			next := s.app.pasted.UseSaved(name, o.req.Current())
			o.req.Edit(func(v *model.RequestVersion) { *v = next })
		}
	})
}

// RevealPasted is the held values of the request, by name, for the person who asks to see them. It is returned to
// that call only, and is never part of a published view.
func (s *RequestService) RevealPasted(node string) map[string]string {
	out := map[string]string{}
	s.with(node, func(o *openRequest) {
		for _, name := range s.app.pasted.Held(o.req.Current()) {
			out[name] = s.app.pasted.Value(name)
		}
	})
	return out
}
