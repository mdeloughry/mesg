package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"golang.org/x/crypto/ssh"
)

// MaxLine is the longest history line accepted, in bytes: a full body
// escaped as JSON plus both signatures fits several times over.
const MaxLine = 64 << 10

// Problem is one thing wrong with a channel's history.
type Problem struct {
	Line int
	Seq  int64 // 0 when the line couldn't be read
	Err  error
}

func (p Problem) String() string {
	if p.Seq == 0 {
		return fmt.Sprintf("line %d: %v", p.Line, p.Err)
	}

	return fmt.Sprintf("line %d (seq %d): %v", p.Line, p.Seq, p.Err)
}

// Report is the result of checking a channel's history.
type Report struct {
	Channel  string
	Messages int
	FirstSeq int64
	LastSeq  int64
	// Authors maps each uid to the fingerprints of the keys it signed with.
	Authors  map[int64][]string
	Problems []Problem
}

// OK reports whether every message verified and the history is complete.
func (r Report) OK() bool { return r.Messages > 0 && len(r.Problems) == 0 }

// VerifyHistory checks a channel's history, given as JSON Lines in seq
// order (one Message per line), against node, the home node's key. Every
// message must verify, belong to one channel, follow the previous seq by
// exactly one, have a later time, and have a msgid not seen before. It
// keeps going after a problem, so one report lists all of them.
func VerifyHistory(r io.Reader, node ssh.PublicKey) Report {
	report := Report{Authors: map[int64][]string{}}
	seen := map[string]bool{}
	keys := map[int64]map[string]bool{}
	var prev *Message

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 4096), MaxLine)
	line := 0
	for scanner.Scan() {
		line++
		raw := bytes.TrimSpace(scanner.Bytes())
		if len(raw) == 0 {
			continue
		}

		var m Message
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&m); err != nil {
			report.Problems = append(report.Problems, Problem{Line: line, Err: fmt.Errorf("%w: %v", ErrInvalid, err)})
			continue
		}
		problem := func(format string, args ...any) {
			report.Problems = append(report.Problems, Problem{Line: line, Seq: m.Seq, Err: fmt.Errorf(format, args...)})
		}

		report.Messages++
		if report.Messages == 1 {
			report.Channel, report.FirstSeq = m.Channel, m.Seq
		}
		report.LastSeq = max(report.LastSeq, m.Seq)

		author, err := m.Verify(node)
		if err != nil {
			problem("%w", err)
		} else {
			if keys[m.UID] == nil {
				keys[m.UID] = map[string]bool{}
			}
			keys[m.UID][ssh.FingerprintSHA256(author)] = true
		}

		if m.Channel != report.Channel {
			problem("channel %q, but the history is %q", m.Channel, report.Channel)
		}
		if seen[m.MsgID] {
			problem("msgid %s used twice", m.MsgID)
		}
		seen[m.MsgID] = true
		if prev != nil {
			if m.Seq != prev.Seq+1 {
				problem("seq follows %d: messages missing or out of order", prev.Seq)
			}
			if m.Time <= prev.Time {
				problem("time %d isn't after the previous message's %d", m.Time, prev.Time)
			}
		}
		prev = &m
	}
	if err := scanner.Err(); err != nil {
		report.Problems = append(report.Problems, Problem{Line: line + 1, Err: err})
	}

	for uid, set := range keys {
		for fp := range set {
			report.Authors[uid] = append(report.Authors[uid], fp)
		}
		sort.Strings(report.Authors[uid])
	}

	return report
}
