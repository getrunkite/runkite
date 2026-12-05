package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/getrunkite/runkite/internal/evidenceexport"
)

type evidenceBrowserReceipt struct {
	CollectionComplete bool   `json:"collection_complete"`
	EventsReturned     int    `json:"events_returned"`
	PrefixSHA256       string `json:"prefix_sha256"`
	Size               int    `json:"size"`
}

func checkEvidenceBrowserCapture(body []byte) (evidenceBrowserReceipt, bool) {
	if len(body) == 0 || len(body) > evidenceexport.MaxBytes || body[len(body)-1] != '\n' {
		return evidenceBrowserReceipt{}, false
	}
	lines := bytes.Split(body[:len(body)-1], []byte{'\n'})
	var terminal evidenceexport.Terminal
	if len(lines) < 3 || json.Unmarshal(lines[len(lines)-1], &terminal) != nil || terminal.Type != "completeness" || terminal.HistoryComplete || terminal.RecordsBeforeTerminal != len(lines)-1 {
		return evidenceBrowserReceipt{}, false
	}
	prefix := body[:len(body)-len(lines[len(lines)-1])-1]
	hash := sha256.Sum256(prefix)
	if terminal.PrefixBytes != len(prefix) || terminal.PrefixSHA256 != hex.EncodeToString(hash[:]) {
		return evidenceBrowserReceipt{}, false
	}
	return evidenceBrowserReceipt{terminal.CollectionComplete, terminal.EventsReturned, terminal.PrefixSHA256, len(body)}, true
}
