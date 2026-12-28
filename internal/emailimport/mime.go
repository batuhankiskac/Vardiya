// Package emailimport turns job-alert e-mails (LinkedIn, Kariyer.net,
// Youthall, Indeed, Glassdoor) into job candidates without any OAuth: the
// user drops .eml/.mbox files, pastes an e-mail, or lets the optional IMAP
// fetcher read a folder. This file parses MIME; urls.go classifies links;
// extract.go builds candidates; imap.go is the thin read-only IMAP layer.
//
// Invariants: nothing here touches the network except imap.go, parsing never
// panics on hostile input (depth, size and count caps), and a message is
// treated as untrusted data: only links are taken from it, never instructions.
package emailimport

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"

	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/model"
)

// Limits protect the app from a hostile or accidentally huge file.
const (
	maxPartBytes = 8 << 20 // one decoded text part
	maxMimeDepth = 8
	maxMessages  = 2000 // per input (mbox)
	maxMimeParts = 64
)

// Message is one parsed e-mail, reduced to what candidate extraction needs.
type Message struct {
	From      string // address only, lower case ("jobalerts-noreply@linkedin.com")
	FromName  string
	Subject   string
	Date      time.Time
	MessageID string
	Text      string // text/plain parts joined
	HTML      string // text/html parts joined
}

// FromDomain returns the domain part of the sender address.
func (m Message) FromDomain() string {
	if i := strings.LastIndexByte(m.From, '@'); i >= 0 {
		return m.From[i+1:]
	}
	return ""
}

// DateString renders the e-mail date in model.TimeFormat ("" when unknown).
func (m Message) DateString() string { return model.FormatTime(m.Date) }

var wordDecoder = &mime.WordDecoder{CharsetReader: func(label string, r io.Reader) (io.Reader, error) {
	return charset.NewReaderLabel(label, r)
}}

func decodeHeader(s string) string {
	s = toUTF8([]byte(s), "") // some senders put raw 8-bit letters in headers
	d, err := wordDecoder.DecodeHeader(s)
	if err != nil {
		return s
	}
	return strings.ToValidUTF8(strings.TrimSpace(d), "�")
}

// ParseInput accepts a single RFC 822 message (.eml), an mbox file, or plain
// pasted text/HTML with no headers, and returns the parsed messages.
func ParseInput(data []byte) ([]Message, error) {
	// Notepad writes "Unicode" text as UTF-16 with a byte order mark.
	if bytes.HasPrefix(data, []byte("\xff\xfe")) || bytes.HasPrefix(data, []byte("\xfe\xff")) {
		if d, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(data); err == nil {
			data = d
		}
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	data = bytes.TrimLeft(data, " \t\r\n")
	if len(data) == 0 {
		return nil, i18n.NewError("emailimport.emptyContent")
	}
	var raws [][]byte
	if looksLikeMbox(data) {
		raws = splitMbox(data)
	} else {
		raws = [][]byte{data}
	}
	var out []Message
	for _, raw := range raws {
		if len(out) >= maxMessages {
			break
		}
		m, err := ParseMessage(raw)
		if err != nil {
			continue
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, i18n.NewError("emailimport.couldNotReadTheEmail")
	}
	return out, nil
}

var mboxFrom = regexp.MustCompile(`^From \S+.*\d{4}`)

func looksLikeMbox(data []byte) bool {
	line, _, _ := bytes.Cut(data, []byte("\n"))
	return mboxFrom.Match(bytes.TrimRight(line, "\r"))
}

// splitMbox splits on "From " separator lines that follow a blank line.
func splitMbox(data []byte) [][]byte {
	var out [][]byte
	var cur [][]byte
	flush := func() {
		if len(cur) > 0 {
			out = append(out, bytes.Join(cur, []byte("\n")))
			cur = nil
		}
	}
	prevBlank := true
	for _, line := range bytes.Split(data, []byte("\n")) {
		trimmed := bytes.TrimRight(line, "\r")
		if prevBlank && mboxFrom.Match(trimmed) {
			flush()
			prevBlank = false
			continue // the separator line itself is not part of the message
		}
		prevBlank = len(trimmed) == 0
		if bytes.HasPrefix(line, []byte(">From ")) {
			line = line[1:] // mboxrd unescaping
		}
		cur = append(cur, line)
	}
	flush()
	return out
}

// ParseMessage parses one message. Input without any recognizable header is
// treated as a pasted body (HTML when it contains markup, else text).
func ParseMessage(raw []byte) (Message, error) {
	var m Message
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		if fixed := dropStrayHeaders(raw); fixed != nil {
			msg, err = mail.ReadMessage(bytes.NewReader(fixed))
		}
	}
	if err != nil || !hasMailHeaders(msg.Header) {
		return pastedBody(raw), nil
	}
	// Parsed before decoding: a decoded name may contain a comma.
	from := msg.Header.Get("From")
	f, err := (&mail.AddressParser{WordDecoder: wordDecoder}).Parse(from)
	if err != nil {
		f, err = mail.ParseAddress(decodeHeader(from))
	}
	if err == nil {
		m.From, m.FromName = strings.ToLower(f.Address), decodeHeader(f.Name) // some senders quote the encoded name
	} else {
		m.From = strings.ToLower(extractAddr(from))
	}
	m.Subject = decodeHeader(msg.Header.Get("Subject"))
	m.MessageID = strings.TrimSpace(msg.Header.Get("Message-Id"))
	if d, err := msg.Header.Date(); err == nil {
		m.Date = d.UTC()
	}
	var parts int
	walkEntity(&m, textproto(msg.Header), msg.Body, 0, &parts)
	return m, nil
}

func textproto(h mail.Header) func(string) string { return func(k string) string { return h.Get(k) } }

func hasMailHeaders(h mail.Header) bool {
	for _, k := range []string{"From", "Subject", "Date", "Content-Type", "Mime-Version", "Message-Id", "To"} {
		if h.Get(k) != "" {
			return true
		}
	}
	return false
}

var (
	reHeaderLine = regexp.MustCompile(`^(?:[!-9;-~]+[ \t]*:|[ \t])`)
	reMailSource = regexp.MustCompile(`(?im)^(?:received|content-type|mime-version|message-id):`)
)

// dropStrayHeaders leaves out the header lines of a mail that are none (a long
// header wrapped without an indent). It returns nil for text that is no mail
// source, such as a pasted "From: ... Subject: ..." with the message below it.
func dropStrayHeaders(raw []byte) []byte {
	head, _, found := bytes.Cut(bytes.ReplaceAll(raw[:min(len(raw), 256<<10)], []byte("\r\n"), []byte("\n")), []byte("\n\n"))
	if !found || !reHeaderLine.Match(head) || !reMailSource.Match(head) {
		return nil
	}
	return keepHeaderLines(raw, true, nil)
}

// keepHeaderLines drops the lines that are no header from the head of raw
// (inHead) and from the head of each part of a multipart with that boundary.
func keepHeaderLines(raw []byte, inHead bool, boundary []byte) []byte {
	out := make([]byte, 0, len(raw))
	for line := range bytes.Lines(raw) {
		text := bytes.TrimRight(line, "\r\n")
		switch {
		case len(text) == 0:
			inHead = false
		case boundary != nil && bytes.Equal(bytes.TrimRight(text, " \t"), boundary):
			inHead = true
		case inHead && !reHeaderLine.Match(text):
			continue
		}
		out = append(out, line...)
	}
	return out
}

var reAddr = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+`)

func extractAddr(s string) string { return reAddr.FindString(s) }

func pastedBody(raw []byte) Message {
	s := toUTF8(raw[:min(len(raw), maxPartBytes)], "")
	var m Message
	low := strings.ToLower(s)
	if strings.Contains(low, "<a ") || strings.Contains(low, "<html") || strings.Contains(low, "<body") || strings.Contains(low, "<table") {
		m.HTML = s
	} else {
		m.Text = s
	}
	return m
}

var reBoundary = regexp.MustCompile(`(?i)^\s*(multipart/[a-z.+-]+)\s*;.*?\bboundary="?([^";\s]+)`)

var reCharset = regexp.MustCompile(`(?i)\bcharset="?([\w.:-]+)`)

// walkEntity decodes one MIME entity into m, recursing into multiparts and
// forwarded messages. header gives case-insensitive header access.
func walkEntity(m *Message, header func(string) string, body io.Reader, depth int, parts *int) {
	if depth > maxMimeDepth || *parts > maxMimeParts {
		return
	}
	*parts++
	ctype, params, err := mime.ParseMediaType(header("Content-Type"))
	if b := reBoundary.FindStringSubmatch(header("Content-Type")); err != nil && b != nil {
		// Some senders leave a boundary with "=" or ":" in it unquoted.
		ctype, params = b[1], map[string]string{"boundary": b[2]}
	} else if errors.Is(err, mime.ErrInvalidMediaParameter) {
		// The type is known; one parameter is broken (name=Teklif Mektubu.pdf).
		params = map[string]string{}
		if c := reCharset.FindStringSubmatch(header("Content-Type")); c != nil {
			params["charset"] = c[1]
		}
	} else if err != nil || ctype == "" {
		ctype, params = "text/plain", map[string]string{}
	}
	ctype = strings.ToLower(ctype)
	if strings.HasPrefix(ctype, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return
		}
		data, _ := io.ReadAll(io.LimitReader(body, maxPartBytes*2))
		mr := multipart.NewReader(bytes.NewReader(data), boundary)
		for n, done, repaired := 0, 0, false; ; n++ {
			p, err := mr.NextRawPart()
			if err != nil && err != io.EOF && !repaired {
				// A header line without a colon: once more without it, behind the parts already read.
				repaired = true
				if fixed := keepHeaderLines(data, false, []byte("--"+boundary)); len(fixed) < len(data) {
					mr, done, n = multipart.NewReader(bytes.NewReader(fixed), boundary), n, -1
					continue
				}
			}
			if err != nil {
				return
			}
			if n < done {
				continue
			}
			walkEntity(m, p.Header.Get, p, depth+1, parts)
		}
	}
	disp, _, _ := mime.ParseMediaType(header("Content-Disposition"))
	if strings.EqualFold(disp, "attachment") && ctype != "message/rfc822" {
		return
	}
	data := decodeBody(header("Content-Transfer-Encoding"), body)
	switch ctype {
	case "message/rfc822":
		// A forwarded alert: its content counts as part of this message.
		if inner, err := mail.ReadMessage(bytes.NewReader(data)); err == nil {
			walkEntity(m, textproto(inner.Header), inner.Body, depth+1, parts)
		}
	case "text/plain", "text/html":
		text := toUTF8(data, params["charset"])
		if ctype == "text/html" {
			m.HTML += text + "\n"
		} else {
			m.Text += text + "\n"
		}
	}
}

var (
	reSoftBreak = regexp.MustCompile(`=[ \t]*\r?\n`)
	reQP        = regexp.MustCompile(`=[0-9A-Fa-f]{2}`)
)

func decodeBody(cte string, r io.Reader) []byte {
	r = io.LimitReader(r, maxPartBytes)
	switch strings.ToLower(strings.TrimSpace(cte)) {
	case "base64":
		raw, _ := io.ReadAll(r)
		return decodeBase64(raw)
	case "quoted-printable":
		raw, _ := io.ReadAll(r)
		out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw)))
		if err != nil { // the reader stops at the first stray byte: do without it
			out = reQP.ReplaceAllFunc(reSoftBreak.ReplaceAll(raw, nil), func(b []byte) []byte {
				v, _ := strconv.ParseUint(string(b[1:]), 16, 8)
				return []byte{byte(v)}
			})
		}
		return out
	default:
		out, _ := io.ReadAll(r)
		return out
	}
}

// decodeBase64 reads on after padding inside the body (senders that encode piece
// by piece) and stops at a line that is no base64, the footer of a gateway.
func decodeBase64(raw []byte) []byte {
	out := make([]byte, 0, base64.RawStdEncoding.DecodedLen(len(raw)))
	group := make([]byte, 0, 4)
	flush := func() {
		var b [3]byte
		n, _ := base64.RawStdEncoding.Decode(b[:], group)
		out, group = append(out, b[:n]...), group[:0]
	}
	for line := range bytes.Lines(raw) {
		bad := reNoBase64.FindIndex(line)
		if bad != nil {
			// A body on one line may run into the closing boundary; a footer has words.
			if run := line[:bad[0]]; len(run) < 40 || bytes.ContainsAny(run, " \t") {
				break
			}
			line = line[:bad[0]]
		}
		for _, c := range line {
			switch c {
			case ' ', '\t', '\r', '\n':
			case '=':
				flush()
			default:
				if group = append(group, c); len(group) == 4 {
					flush()
				}
			}
		}
		if bad != nil {
			break
		}
	}
	flush()
	return out
}

var reNoBase64 = regexp.MustCompile(`[^A-Za-z0-9+/=\s]`)

func toUTF8(data []byte, label string) string {
	if label != "" && !strings.EqualFold(label, "utf-8") && !strings.EqualFold(label, "us-ascii") {
		if cr, err := charset.NewReaderLabel(label, bytes.NewReader(data)); err == nil {
			if out, err := io.ReadAll(cr); err == nil {
				return string(out)
			}
		}
	}
	if !utf8.Valid(data) && !strings.EqualFold(label, "utf-8") {
		// Turkish mail without a charset is nearly always windows-1254.
		if out, err := charmap.Windows1254.NewDecoder().Bytes(data); err == nil {
			return string(out)
		}
	}
	return strings.ToValidUTF8(string(data), "�")
}
