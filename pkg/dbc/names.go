package dbc

import (
	"fmt"
	"strings"

	signals "github.com/gaucho-racing/mapache/pkg/signal"
)

// SignalName is the Mapache signal a DBC signal decodes into: the node that
// sends its message and its own name, lowercased, as node.signal. Messages
// with no transmitter fall back to the message name.
func SignalName(m Message, s Signal) string {
	node := m.Transmitter
	if node == "" || isNoNode(node) {
		node = m.Name
	}
	return normalizeName(node) + "." + normalizeName(s.Name)
}

func normalizeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// assignSignalNames sets every signal's Mapache name and warns about names
// that are invalid or that more than one message would write.
func assignSignalNames(db *Database) {
	type source struct {
		message string
		line    int
	}
	sources := map[string][]source{}
	var order []string
	for mi := range db.Messages {
		m := &db.Messages[mi]
		for si := range m.Signals {
			s := &m.Signals[si]
			s.MapacheName = SignalName(*m, *s)
			if err := signals.ValidateName(s.MapacheName); err != nil {
				db.Warnings = append(db.Warnings, Diagnostic{
					Line:    s.line,
					Message: fmt.Sprintf("signal %s of %s can't be stored as %s: %v", s.Name, m.Name, s.MapacheName, err),
				})
				continue
			}
			if _, ok := sources[s.MapacheName]; !ok {
				order = append(order, s.MapacheName)
			}
			sources[s.MapacheName] = append(sources[s.MapacheName], source{m.Name, s.line})
		}
	}
	for _, name := range order {
		list := sources[name]
		if len(list) < 2 {
			continue
		}
		messages := make([]string, len(list))
		for i, src := range list {
			messages[i] = src.message
		}
		db.Warnings = append(db.Warnings, Diagnostic{
			Line:    list[1].line,
			Message: fmt.Sprintf("%s would be written by %d messages: %s", name, len(list), strings.Join(messages, ", ")),
		})
	}
}
