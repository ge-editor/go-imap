package imapserver_test

import (
	"net"
	"reflect"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// sortSession records the SORT arguments and returns fixed numbers.
type sortSession struct {
	imapserver.Session
	kind     imapserver.NumKind
	criteria *imap.SearchCriteria
	sort     []imapserver.SortCriterion
}

func (s *sortSession) Sort(kind imapserver.NumKind, criteria *imap.SearchCriteria, sortCriteria []imapserver.SortCriterion) ([]uint32, error) {
	s.kind, s.criteria, s.sort = kind, criteria, sortCriteria
	return []uint32{3, 1, 2}, nil
}

func startSortServer(t *testing.T, withSort bool) (*imapclient.Client, *sortSession) {
	t.Helper()
	mem := imapmemserver.New()
	user := imapmemserver.NewUser("u", "p")
	user.Create("INBOX", nil)
	mem.AddUser(user)
	sess := &sortSession{}
	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			if !withSort {
				return mem.NewSession(), nil, nil
			}
			sess.Session = mem.NewSession()
			return sess, nil, nil
		},
		InsecureAuth: true,
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapSort: {}},
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go server.Serve(ln)
	t.Cleanup(func() { server.Close() })
	c, err := imapclient.DialInsecure(ln.Addr().String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.Login("u", "p").Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Select("INBOX", nil).Wait(); err != nil {
		t.Fatal(err)
	}
	return c, sess
}

func TestSort(t *testing.T) {
	c, sess := startSortServer(t, true)
	if !c.Caps().Has(imap.CapSort) {
		t.Fatalf("SORT not advertised: %v", c.Caps())
	}
	nums, err := c.UIDSort(&imapclient.SortOptions{
		SearchCriteria: &imap.SearchCriteria{Flag: []imap.Flag{imap.FlagSeen}},
		SortCriteria:   []imapclient.SortCriterion{{Key: imapclient.SortKeyDate, Reverse: true}, {Key: imapclient.SortKeySubject}},
	}).Wait()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(nums, []uint32{3, 1, 2}) {
		t.Errorf("nums %v", nums)
	}
	if sess.kind != imapserver.NumKindUID || !reflect.DeepEqual(sess.criteria.Flag, []imap.Flag{imap.FlagSeen}) ||
		!reflect.DeepEqual(sess.sort, []imapserver.SortCriterion{{Key: imapserver.SortKeyDate, Reverse: true}, {Key: imapserver.SortKeySubject}}) {
		t.Errorf("session got %v %+v %v", sess.kind, sess.criteria, sess.sort)
	}
	if _, err := c.Sort(&imapclient.SortOptions{SearchCriteria: &imap.SearchCriteria{},
		SortCriteria: []imapclient.SortCriterion{{Key: imapclient.SortKeyArrival}}}).Wait(); err != nil || sess.kind != imapserver.NumKindSeq {
		t.Errorf("seq sort: %v %v", err, sess.kind)
	}
	if _, err := c.Sort(&imapclient.SortOptions{SearchCriteria: &imap.SearchCriteria{},
		SortCriteria: []imapclient.SortCriterion{{Key: "BOGUS"}}}).Wait(); err == nil {
		t.Error("unknown sort key accepted")
	}
}

// Sessions that don't implement SessionSort don't advertise SORT and reject it.
func TestSortUnsupported(t *testing.T) {
	c, _ := startSortServer(t, false)
	if c.Caps().Has(imap.CapSort) {
		t.Error("SORT advertised")
	}
	if _, err := c.Sort(&imapclient.SortOptions{SearchCriteria: &imap.SearchCriteria{},
		SortCriteria: []imapclient.SortCriterion{{Key: imapclient.SortKeyArrival}}}).Wait(); err == nil {
		t.Error("SORT accepted")
	}
}
