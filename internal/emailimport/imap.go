package emailimport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// IMAP limits: a check is bounded so a huge mailbox cannot stall the app.
const (
	maxFetchPerCheck = 100
	maxMessageBytes  = 3 << 20
	largeHeadBytes   = 512 << 10 // read of a larger message
	firstRunLookback = 30 * 24 * time.Hour
	imapTimeout      = 45 * time.Second
	dialTimeout      = 20 * time.Second
)

// Security modes of the IMAP connection.
const (
	SecurityTLS      = "tls"      // implicit TLS, usually port 993
	SecuritySTARTTLS = "starttls" // upgrade on port 143
	SecurityNone     = "none"     // loopback only (tests, local bridges)
)

// IMAPConfig is the connection and filter configuration. The password is
// passed separately: it lives in the OS keychain, never in this struct's
// persisted form.
type IMAPConfig struct {
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Security string   `json:"security"`
	Username string   `json:"username"`
	Folder   string   `json:"folder"`  // mailbox or label, default INBOX
	Senders  []string `json:"senders"` // substring match on From; empty = known alert senders
}

// DefaultSenders are the alert senders used when the filter is empty.
var DefaultSenders = []string{"linkedin.com", "kariyer.net", "youthall.com", "indeed.com", "glassdoor.com"}

// IMAPState is what is remembered between checks.
type IMAPState struct {
	UIDValidity uint32 `json:"uidValidity"`
	LastUID     uint32 `json:"lastUid"`
}

// FetchResult is the outcome of one check.
type FetchResult struct {
	Messages [][]byte  // raw RFC 822 messages, oldest first
	State    IMAPState // to persist after the messages were handled
	More     bool      // the per-check cap was hit: check again for the rest
}

// Validate normalizes and checks the configuration.
func (c *IMAPConfig) Validate() error {
	c.Host = strings.TrimSpace(c.Host)
	c.Username = strings.TrimSpace(c.Username)
	c.Folder = strings.TrimSpace(c.Folder)
	if c.Folder == "" {
		c.Folder = "INBOX"
	}
	if c.Security == "" {
		c.Security = SecurityTLS
	}
	if c.Port == 0 {
		c.Port = map[string]int{SecurityTLS: 993, SecuritySTARTTLS: 143, SecurityNone: 143}[c.Security]
	}
	switch {
	case c.Host == "" || strings.ContainsAny(c.Host, " /\\"):
		return i18n.NewError("emailimport.serverIsRequired")
	case c.Username == "":
		return i18n.NewError("emailimport.usernameIsRequired")
	case c.Port < 1 || c.Port > 65535:
		return i18n.NewError("emailimport.invalidPort")
	case c.Security != SecurityTLS && c.Security != SecuritySTARTTLS && c.Security != SecurityNone:
		return i18n.NewError("emailimport.invalidSecurityMode")
	case c.Security == SecurityNone && !isLoopback(c.Host):
		return i18n.NewError("emailimport.anUnencryptedConnectionIsAllowed")
	}
	var senders []string
	for _, s := range c.Senders {
		if s = strings.TrimSpace(s); s != "" {
			senders = append(senders, s)
		}
	}
	c.Senders = senders
	return nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// startClient starts the IMAP client on conn, with TLS as configured. It does not
// return before conn answers or is closed.
func startClient(ctx context.Context, cfg IMAPConfig, conn net.Conn) (*imapclient.Client, error) {
	tlsCfg := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
	switch cfg.Security {
	case SecuritySTARTTLS:
		return imapclient.NewStartTLS(conn, &imapclient.Options{TLSConfig: tlsCfg})
	case SecurityNone:
		return imapclient.New(conn, nil), nil
	default:
		tlsCfg.NextProtos = []string{"imap"}
		c := tls.Client(conn, tlsCfg)
		ctx, cancel := context.WithTimeout(ctx, dialTimeout)
		defer cancel()
		if err := c.HandshakeContext(ctx); err != nil {
			return nil, err
		}
		return imapclient.New(c, nil), nil
	}
}

// FetchNew connects read-only, finds messages from the configured senders
// with a UID above the remembered one (first run: the last 30 days) and
// returns their raw bytes. It never changes anything on the server: the
// mailbox is opened with EXAMINE and bodies are fetched with BODY.PEEK.
func FetchNew(ctx context.Context, cfg IMAPConfig, password string, st IMAPState) (FetchResult, error) {
	return fetch(ctx, cfg, password, st, true)
}

// FetchResponses reads recent messages from the whole folder (no sender
// filter) so employer replies can be scanned as well as job-board alerts. It
// uses the same read-only, BODY.PEEK path and the same UID state shape as
// FetchNew, in its own state key at the service layer.
func FetchResponses(ctx context.Context, cfg IMAPConfig, password string, st IMAPState) (FetchResult, error) {
	return fetch(ctx, cfg, password, st, false)
}

func fetch(ctx context.Context, cfg IMAPConfig, password string, st IMAPState, filterSenders bool) (FetchResult, error) {
	var res FetchResult
	if err := cfg.Validate(); err != nil {
		return res, err
	}
	conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(ctx, "tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		return res, fmt.Errorf(i18n.L("emailimport.couldNotConnectToThe"), err)
	}
	defer conn.Close()
	done := make(chan struct{})
	defer close(done)
	// Cancel or time out by closing the connection. This starts before STARTTLS:
	// a server that greets and then says nothing must not hold the check forever.
	go func() {
		select {
		case <-ctx.Done():
		case <-time.After(imapTimeout * 4):
		case <-done:
			return
		}
		conn.Close()
	}()
	c, err := startClient(ctx, cfg, conn)
	if err != nil {
		return res, fmt.Errorf(i18n.L("emailimport.couldNotConnectToThe"), err)
	}
	defer c.Close()

	if err := c.Login(cfg.Username, password).Wait(); err != nil {
		// Only a refusal is about the password: a new one does not help a server that is down.
		var no *imap.Error
		if !errors.As(err, &no) || no.Type != imap.StatusResponseTypeNo || slices.Contains([]imap.ResponseCode{imap.ResponseCodeUnavailable, imap.ResponseCodeInUse, imap.ResponseCodeLimit, imap.ResponseCodeServerBug}, no.Code) {
			return res, fmt.Errorf(i18n.L("emailimport.couldNotConnectToThe"), err)
		}
		return res, fmt.Errorf(i18n.L("emailimport.loginFailedCheckTheApp"), err)
	}
	defer func() { c.Logout().Wait() }() // the call must run at return, not at defer time

	sel, err := c.Select(cfg.Folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return res, fmt.Errorf(i18n.L("emailimport.couldNotOpenTheFolder"), cfg.Folder, err)
	}
	res.State = st
	if st.UIDValidity != sel.UIDValidity {
		res.State = IMAPState{UIDValidity: sel.UIDValidity}
	}
	last := imap.UID(res.State.LastUID)

	base := imap.SearchCriteria{}
	if last > 0 {
		base.UID = []imap.UIDSet{{imap.UIDRange{Start: last + 1, Stop: 0}}}
	} else {
		base.Since = time.Now().Add(-firstRunLookback)
	}
	seen := map[imap.UID]bool{}
	if filterSenders {
		senders := cfg.Senders
		if len(senders) == 0 {
			senders = DefaultSenders
		}
		for _, s := range senders {
			crit := base
			crit.Header = []imap.SearchCriteriaHeaderField{{Key: "From", Value: s}}
			data, err := c.UIDSearch(&crit, nil).Wait()
			if err != nil {
				return res, fmt.Errorf(i18n.L("emailimport.searchFailed"), err)
			}
			for _, u := range data.AllUIDs() {
				if u > last { // "n:*" always includes the newest message
					seen[u] = true
				}
			}
		}
	} else {
		data, err := c.UIDSearch(&base, nil).Wait()
		if err != nil {
			return res, fmt.Errorf(i18n.L("emailimport.searchFailed"), err)
		}
		for _, u := range data.AllUIDs() {
			if u > last {
				seen[u] = true
			}
		}
	}
	uids := make([]imap.UID, 0, len(seen))
	for u := range seen {
		if sel.UIDNext > 0 && u >= sel.UIDNext {
			// Arrived during the searches: one from a sender searched before may
			// have too. The next check reads both.
			continue
		}
		uids = append(uids, u)
	}
	slices.Sort(uids)
	if len(uids) > maxFetchPerCheck {
		uids, res.More = uids[:maxFetchPerCheck], true
	}
	if len(uids) == 0 {
		if sel.UIDNext > 1 {
			res.State.LastUID = uint32(sel.UIDNext) - 1
		}
		return res, nil
	}

	sizes, err := c.Fetch(imap.UIDSetNum(uids...), &imap.FetchOptions{UID: true, RFC822Size: true}).Collect()
	if err != nil {
		return res, fmt.Errorf(i18n.L("emailimport.couldNotGetTheMessage"), err)
	}
	size := map[imap.UID]int64{}
	for _, m := range sizes {
		size[m.UID] = m.RFC822Size
	}
	// In small batches, oldest first: what was read before the line dropped or the
	// time ran out counts, else a slow line would start over at every check.
	var refusal error // of the messages since the last one that was read
	refused := 0
	for len(uids) > 0 {
		n, bytes := 0, int64(0)
		for n < len(uids) && n < batchMessages && (n == 0 || bytes+min(size[uids[n]], maxMessageBytes) <= batchBytes) {
			bytes += min(size[uids[n]], maxMessageBytes)
			n++
		}
		msgs, err := fetchBatch(c, uids[:n], size)
		if serverRefused(err) {
			// One message the server cannot hand out must not hide the others for good.
			msgs, err = nil, nil
			for _, u := range uids[:n] {
				one, oerr := fetchBatch(c, []imap.UID{u}, size)
				if serverRefused(oerr) {
					refusal = oerr
					refused++
					continue
				}
				if err = oerr; err != nil {
					break
				}
				if len(one) > 0 {
					refusal, refused = nil, 0
					res.Messages = append(res.Messages, one...)
					res.State.LastUID = uint32(u)
				}
			}
			if err == nil && refused >= batchMessages {
				err = refusal // it is the server, not a message
			}
		} else if len(msgs) > 0 {
			refusal, refused = nil, 0
		}
		if err != nil {
			if res.State.LastUID > uint32(last) && ctx.Err() == nil {
				res.More = true
				return res, nil
			}
			return res, fmt.Errorf(i18n.L("emailimport.couldNotFetchTheMessages"), err)
		}
		res.Messages = append(res.Messages, msgs...)
		if refusal == nil {
			res.State.LastUID = uint32(uids[n-1])
		}
		uids = uids[n:]
	}
	if refusal != nil && (refused > 1 || len(res.Messages) == 0) {
		// Nothing after them was read: the server may only be busy. The next check asks again.
		if len(res.Messages) > 0 {
			return res, nil
		}
		return res, fmt.Errorf(i18n.L("emailimport.couldNotFetchTheMessages"), refusal)
	}
	if !res.More && sel.UIDNext > 1 {
		res.State.LastUID = max(res.State.LastUID, uint32(sel.UIDNext)-1)
	}
	return res, nil
}

// serverRefused reports an answer NO or BAD on a connection that still works.
func serverRefused(err error) bool {
	var e *imap.Error
	return errors.As(err, &e) && e.Type != imap.StatusResponseTypeBye
}

// What one FETCH asks for at most.
const (
	batchMessages = 10
	batchBytes    = 2 << 20
)

// fetchBatch returns the source of the messages in the order of uids; those that
// are gone or have no size are left out.
func fetchBatch(c *imapclient.Client, uids []imap.UID, size map[imap.UID]int64) ([][]byte, error) {
	var want, large imap.UIDSet
	for _, u := range uids {
		if n, ok := size[u]; !ok {
			continue
		} else if n > maxMessageBytes {
			large.AddNum(u)
		} else {
			want.AddNum(u)
		}
	}
	raw := map[imap.UID][]byte{}
	for _, part := range []struct {
		want imap.UIDSet
		body *imap.FetchItemBodySection
	}{
		{want, &imap.FetchItemBodySection{Peek: true}},
		// The text comes before the attachments, which are not needed.
		{large, &imap.FetchItemBodySection{Peek: true, Partial: &imap.SectionPartial{Size: largeHeadBytes}}},
	} {
		if len(part.want) == 0 {
			continue
		}
		msgs, err := c.Fetch(part.want, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{part.body}}).Collect()
		if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			if b := m.FindBodySection(part.body); b != nil {
				raw[m.UID] = b
			}
		}
	}
	var out [][]byte
	for _, u := range uids {
		if b := raw[u]; b != nil {
			out = append(out, b)
		}
	}
	return out, nil
}
