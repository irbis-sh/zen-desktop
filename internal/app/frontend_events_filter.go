package app

import (
	"log"

	nrule "github.com/irbis-sh/zen-desktop/internal/networkrules/rule"
	"github.com/irbis-sh/zen-desktop/internal/process"
)

type filterEventKind string

const (
	filterChannel                       = "filter:action"
	filterEventBlock    filterEventKind = "block"
	filterEventRedirect filterEventKind = "redirect"
	filterEventModify   filterEventKind = "modify"
)

type rulePayload struct {
	RawRule    string `json:"rawRule"`
	FilterName string `json:"filterName"`
}

type processPayload struct {
	ID       int             `json:"id"`
	Name     string          `json:"name"`
	DiskPath string          `json:"diskPath"`
	Via      *processPayload `json:"via,omitempty"`
}

type filterEvent struct {
	Kind    filterEventKind `json:"kind"`
	Method  string          `json:"method"`
	URL     string          `json:"url"`
	To      string          `json:"to,omitempty"`
	Referer string          `json:"referer,omitempty"`
	CNAME   string          `json:"cname,omitempty"` // the CNAME target a rule blocked
	Rules   []rulePayload   `json:"rules"`
	Process processPayload  `json:"process"`
}

func newFilterEvent(kind filterEventKind, method, url, to, referer string, rules []nrule.Rule, processInfo process.Info) filterEvent {
	payloadRules := make([]rulePayload, len(rules))
	for i, rule := range rules {
		filterName := ""
		if rule.FilterName != nil {
			filterName = *rule.FilterName
		}

		payloadRules[i] = rulePayload{
			RawRule:    rule.RawRule,
			FilterName: filterName,
		}
	}

	return filterEvent{
		Kind:    kind,
		Method:  method,
		URL:     url,
		To:      to,
		Referer: referer,
		Rules:   payloadRules,
		Process: newProcessPayload(processInfo),
	}
}

func newProcessPayload(info process.Info) processPayload {
	payload := processPayload{ID: int(info.PID), DiskPath: info.ExecutablePath}
	if name, err := info.Name(); err == nil {
		payload.Name = name
	} else {
		log.Printf("failed to resolve process name for pid %d: %v", info.PID, err)
	}
	if info.Via != nil {
		via := newProcessPayload(*info.Via)
		payload.Via = &via
	}
	return payload
}

func (e *frontendEvents) OnFilterBlock(method, url, referer string, rules []nrule.Rule, processInfo process.Info) {
	e.emit(filterChannel, newFilterEvent(filterEventBlock, method, url, "", referer, rules, processInfo))
}

func (e *frontendEvents) OnFilterRedirect(method, url, to, referer string, rules []nrule.Rule, processInfo process.Info) {
	e.emit(filterChannel, newFilterEvent(filterEventRedirect, method, url, to, referer, rules, processInfo))
}

func (e *frontendEvents) OnFilterModify(method, url, referer string, rules []nrule.Rule, processInfo process.Info) {
	e.emit(filterChannel, newFilterEvent(filterEventModify, method, url, "", referer, rules, processInfo))
}

func (e *frontendEvents) OnFilterBlockCNAME(method, url, cname, referer string, rules []nrule.Rule, processInfo process.Info) {
	event := newFilterEvent(filterEventBlock, method, url, "", referer, rules, processInfo)
	event.CNAME = cname
	e.emit(filterChannel, event)
}
