package imapserver

import (
	"fmt"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/internal/imapwire"
)

// SortKey is a SORT criterion key, as defined in RFC 5256 section 3.
type SortKey string

const (
	SortKeyArrival SortKey = "ARRIVAL"
	SortKeyCc      SortKey = "CC"
	SortKeyDate    SortKey = "DATE"
	SortKeyFrom    SortKey = "FROM"
	SortKeySize    SortKey = "SIZE"
	SortKeySubject SortKey = "SUBJECT"
	SortKeyTo      SortKey = "TO"
)

// SortCriterion is a SORT criterion.
type SortCriterion struct {
	Key     SortKey
	Reverse bool
}

// SessionSort is an IMAP session which supports SORT (RFC 5256).
//
// Servers implementing this interface should advertise imap.CapSort.
type SessionSort interface {
	Session

	// Sort returns the numbers (sequence numbers or UIDs, depending on kind)
	// of the messages matching criteria, sorted by sortCriteria. Messages
	// which compare equal are sorted by increasing sequence number.
	Sort(kind NumKind, criteria *imap.SearchCriteria, sortCriteria []SortCriterion) ([]uint32, error)
}

func (c *Conn) handleSort(dec *imapwire.Decoder, numKind NumKind) error {
	var sortCriteria []SortCriterion
	if !dec.ExpectSP() {
		return dec.Err()
	}
	err := dec.ExpectList(func() error {
		var crit SortCriterion
		var atom string
		if !dec.ExpectAtom(&atom) {
			return dec.Err()
		}
		if strings.EqualFold(atom, "REVERSE") {
			crit.Reverse = true
			if !dec.ExpectSP() || !dec.ExpectAtom(&atom) {
				return dec.Err()
			}
		}
		switch key := SortKey(strings.ToUpper(atom)); key {
		case SortKeyArrival, SortKeyCc, SortKeyDate, SortKeyFrom, SortKeySize, SortKeySubject, SortKeyTo:
			crit.Key = key
		default:
			return &imap.Error{
				Type: imap.StatusResponseTypeBad,
				Code: imap.ResponseCodeClientBug,
				Text: fmt.Sprintf("unknown sort criterion %q", atom),
			}
		}
		sortCriteria = append(sortCriteria, crit)
		return nil
	})
	if err != nil {
		return fmt.Errorf("in sort-criteria: %w", err)
	}

	var charset string
	if !dec.ExpectSP() || !dec.ExpectAString(&charset) || !dec.ExpectSP() {
		return dec.Err()
	}
	switch strings.ToUpper(charset) {
	case "US-ASCII", "UTF-8":
		// nothing to do
	default:
		return &imap.Error{
			Type: imap.StatusResponseTypeNo,
			Code: imap.ResponseCodeBadCharset,
			Text: "Only US-ASCII and UTF-8 are supported SORT charsets",
		}
	}

	var criteria imap.SearchCriteria
	for {
		if err := readSearchKey(&criteria, dec); err != nil {
			return fmt.Errorf("in search-key: %w", err)
		}
		if !dec.SP() {
			break
		}
	}
	if !dec.ExpectCRLF() {
		return dec.Err()
	}

	if err := c.checkState(imap.ConnStateSelected); err != nil {
		return err
	}
	session, ok := c.session.(SessionSort)
	if !ok {
		return &imap.Error{
			Type: imap.StatusResponseTypeBad,
			Text: "Unknown command",
		}
	}

	nums, err := session.Sort(numKind, &criteria, sortCriteria)
	if err != nil {
		return err
	}

	enc := newResponseEncoder(c)
	defer enc.end()
	enc.Atom("*").SP().Atom("SORT")
	for _, num := range nums {
		enc.SP().Number(num)
	}
	return enc.CRLF()
}
