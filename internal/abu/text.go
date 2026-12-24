package abu

import (
	"fmt"
	"io"
	"strings"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

// maxText is over the longest text Abu takes, 50,000 characters of up to
// four bytes, so Abu is the one to refuse a longer one.
const maxText = 1 << 20

// piped is the text on stdin, "" at a terminal.
func (a *app) piped() (string, error) {
	if a.env.StdinIsTerminal {
		return "", nil
	}
	b, err := io.ReadAll(io.LimitReader(a.env.Stdin, maxText+1))
	if err != nil {
		return "", fmt.Errorf("reading the text: %w", err)
	}
	if len(b) > maxText {
		return "", usageError{fmt.Errorf("the text is too long: over %d bytes", maxText)}
	}
	return strings.TrimRight(string(b), "\r\n"), nil
}

// text is args[i], or what's piped in; what names it when there's none.
func (a *app) text(args []string, i int, what string) (string, error) {
	s := ""
	if len(args) > i {
		s = args[i]
	} else {
		var err error
		if s, err = a.piped(); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(s) == "" {
		return "", usageError{fmt.Errorf("%s is missing: pass it as the last argument, or pipe it in", what)}
	}
	return s, nil
}

// who is a name, marked when it's a tool's, an agent's or the caller's own.
func who(p api.Party) string {
	var marks []string
	switch {
	case p.Service:
		marks = append(marks, "tool")
	case p.Type == "agent":
		marks = append(marks, "agent")
	}
	if p.You {
		marks = append(marks, "you")
	}
	if len(marks) == 0 {
		return p.Name
	}
	return p.Name + " (" + strings.Join(marks, ", ") + ")"
}

// messageText is m for people: when, who and where, then its body
// indented, so nothing in a body passes for another message's heading.
// place says where it was written, for messages from all over the board.
func (a *app) messageText(m api.Message, place bool) string {
	head := render.Time(m.CreatedAt, a.env.Location, "2006-01-02 15:04") + "  " + who(m.Author)
	if m.Event != nil {
		head += " " + *m.Event
	}
	switch {
	case place && m.Request != nil && m.Event != nil:
		head += " request " + *m.Request + " in " + m.Channel
	case place && m.Request != nil:
		head += " on request " + *m.Request + " in " + m.Channel
	case place:
		head += " in " + m.Channel
	case m.Event != nil:
		head += " it"
	}
	text := render.Safe(head)
	if m.Body != nil && *m.Body != "" {
		text += "\n" + indented(*m.Body)
	}
	return text
}

// indented is a server's text for a terminal, two spaces in.
func indented(s string) string {
	lines := strings.Split(render.SafeText(strings.TrimRight(s, "\n")), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + l
		}
	}
	return strings.Join(lines, "\n")
}

func (a *app) messagesText(ms []api.Message) string {
	texts := make([]string, 0, len(ms))
	for _, m := range ms {
		texts = append(texts, a.messageText(m, false))
	}
	return strings.Join(texts, "\n\n")
}
