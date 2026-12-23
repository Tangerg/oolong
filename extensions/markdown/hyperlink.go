package markdown

import (
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/idna"

	"github.com/Tangerg/oolong/ui/core/text"
)

const (
	schemeHTTP    = "http"
	schemeHTTPS   = "https"
	schemeMailto  = "mailto"
	bareWebPrefix = "www."
)

// hyperlink is a link of an untrusted document. The label is clickable only if the target
// opens in a browser or a mail program and the label shows no other address.
type hyperlink struct {
	target string
	// openable is true for http, https and mailto. Any other scheme can name a local file
	// or start a program that is registered for it.
	openable bool
	// disguised means that the label shows another address than the target.
	disguised bool
}

func newHyperlink(destination, label string) hyperlink {
	h := hyperlink{target: destination}
	var address addressIdentity
	target, err := url.Parse(destination)
	if err == nil {
		h.openable = openable(target)
		address = identifyAddress(target)
	}
	// Compare what is drawn, which lacks control characters and some zero-width ones.
	shown := text.Line{{Text: label}}.VisibleText()
	h.disguised = disguises(shown, address)
	return h
}

func openable(target *url.URL) bool {
	switch target.Scheme {
	case schemeHTTP, schemeHTTPS:
		return target.Host != ""
	case schemeMailto:
		return target.Opaque != ""
	default:
		return false
	}
}

// labelURLPrefix matches more than a search for links would, because everything in a label
// that looks like an address must agree with the target.
var labelURLPrefix = regexp.MustCompile(`(?i)(?:` + schemeHTTP + `|` + schemeHTTPS + `|` + schemeMailto + `):|` + regexp.QuoteMeta(bareWebPrefix))

var labelAddressStart = regexp.MustCompile(labelURLPrefix.String() + `|[^\s<>]*@`)

func disguises(label string, target addressIdentity) bool {
	// Try the whole label first. A quoted local part and a list of recipients can contain
	// spaces.
	if named := identifyMailboxes(label); named.kind == mailAddress && !labelURLPrefix.MatchString(label) {
		return !named.matches(target)
	}
	for word := range strings.FieldsSeq(label) {
		start := labelAddressStart.FindStringIndex(word)
		if start == nil {
			if address, recognized := identifyBareWebAddress(word); recognized && !address.matches(target) {
				return true
			}
			continue
		}
		if !identifyLabelAddress(word[start[0]:]).matches(target) {
			return true
		}
	}
	return false
}

func identifyBareWebAddress(label string) (addressIdentity, bool) {
	label = strings.Trim(label, "<>(){},;!?\"")
	if _, err := netip.ParseAddr(label); err == nil {
		return addressIdentity{kind: webAddress, name: addressHost(label)}, true
	}
	label = strings.TrimPrefix(label, "//")
	authority, _, _ := strings.Cut(label, "/")
	authority, _, _ = strings.Cut(authority, "?")
	authority, _, _ = strings.Cut(authority, "#")
	// A word with a dot can be a file or a host. Take it for a host, so that the target is
	// shown.
	addressLike := strings.ContainsAny(strings.Trim(authority, ".\u3002\uff0e\uff61"), ".\u3002\uff0e\uff61") || strings.Count(authority, ":") >= 2
	target, err := url.Parse(schemeHTTPS + "://" + label)
	if err != nil {
		return addressIdentity{}, addressLike
	}
	_, ipErr := netip.ParseAddr(target.Hostname())
	if !addressLike && ipErr != nil {
		return addressIdentity{}, false
	}
	return identifyAddress(target), true
}

type addressKind uint8

const (
	unknownAddress addressKind = iota
	webAddress
	mailAddress
)

// addressIdentity is a web host or a set of recipients. Label and target must have the same
// one, but their paths can differ. The local part of a mailbox is case-sensitive.
type addressIdentity struct {
	kind addressKind
	name string
}

func (a addressIdentity) matches(other addressIdentity) bool {
	return a.kind != unknownAddress && a == other
}

func identifyLabelAddress(label string) addressIdentity {
	if strings.HasPrefix(strings.ToLower(label), bareWebPrefix) {
		label = schemeHTTPS + "://" + label
	}
	target, err := url.Parse(label)
	if err == nil && target.Scheme != "" {
		return identifyAddress(target)
	}
	return identifyMailboxes(label)
}

func identifyAddress(target *url.URL) addressIdentity {
	switch target.Scheme {
	case schemeHTTP, schemeHTTPS:
		if host := addressHost(target.Hostname()); host != "" {
			return addressIdentity{kind: webAddress, name: host}
		}
	case schemeMailto:
		return identifyMailto(target)
	}
	return addressIdentity{}
}

var addressDomains = idna.New(idna.MapForLookup(), idna.BidiRule(), idna.VerifyDNSLength(true))

func addressHost(host string) string {
	if address, err := netip.ParseAddr(host); err == nil {
		return address.String()
	}
	canonical, err := addressDomains.ToASCII(host)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(canonical, ".")
}

func identifyMailto(target *url.URL) addressIdentity {
	address, err := url.PathUnescape(target.Opaque)
	if err != nil || target.Fragment != "" {
		return addressIdentity{}
	}
	var recipients strings.Builder
	recipients.WriteString(address)
	for field := range strings.SplitSeq(target.RawQuery, "&") {
		name, value, _ := strings.Cut(field, "=")
		name, err = url.PathUnescape(name)
		if err != nil {
			return addressIdentity{}
		}
		switch strings.ToLower(name) {
		case "to", "cc", "bcc":
			// In mailto a '+' belongs to the mailbox and is not a space.
			value, err = url.PathUnescape(value)
			if err != nil {
				return addressIdentity{}
			}
			if value == "" {
				continue
			}
			if recipients.Len() != 0 {
				recipients.WriteByte(',')
			}
			recipients.WriteString(value)
		}
	}
	return identifyMailboxes(recipients.String())
}

func identifyMailboxes(value string) addressIdentity {
	if !mailboxAddrSpecs(value) {
		return addressIdentity{}
	}
	addresses, err := mail.ParseAddressList(value)
	if err != nil || len(addresses) == 0 {
		return addressIdentity{}
	}
	names := make([]string, 0, len(addresses))
	for _, address := range addresses {
		at := strings.LastIndexByte(address.Address, '@')
		local, domain := address.Address[:at], address.Address[at+1:]
		if !strings.HasPrefix(domain, "[") {
			domain = addressHost(domain)
		}
		if domain == "" {
			return addressIdentity{}
		}
		mailbox := mail.Address{Address: local + "@" + domain}
		names = append(names, mailbox.String())
	}
	slices.Sort(names)
	return addressIdentity{kind: mailAddress, name: strings.Join(slices.Compact(names), ",")}
}

// mailboxAddrSpecs rejects names, comments and groups. net/mail accepts them, but they
// could hide a second address.
func mailboxAddrSpecs(value string) bool {
	var closing rune
	escaped := false
	for _, r := range value {
		if escaped {
			escaped = false
			continue
		}
		switch closing {
		case '"':
			switch r {
			case '\\':
				escaped = true
			case '"':
				closing = 0
			}
		case ']':
			if r == ']' {
				closing = 0
			}
		default:
			switch r {
			case '"':
				closing = '"'
			case '[':
				closing = ']'
			case '<', '>', ':', ';', '(', ')':
				return false
			}
		}
	}
	return closing == 0
}

func (h hyperlink) labelLink() string {
	if h.openable && !h.disguised {
		return h.target
	}
	return ""
}

func (h hyperlink) addressLink() string {
	if h.openable {
		return h.target
	}
	return ""
}
