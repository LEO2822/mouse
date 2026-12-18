package auth

import (
	"net/url"
	"testing"
)

func TestCallback(t *testing.T) {
	q := url.Values{"state": {"bound"}, "code": {"one-time"}}
	if _, e := callback(q, "bound", ""); e == nil {
		t.Fatal("missing registration")
	}
	if id, e := callback(q, "bound", "known"); id != "known" || e != nil {
		t.Fatal(id, e)
	}
	q.Set("client_id", "issued")
	if id, e := callback(q, "bound", ""); id != "issued" || e != nil {
		t.Fatal(id, e)
	}
	if _, e := callback(q, "wrong", ""); e == nil {
		t.Fatal("accepted wrong state")
	}
	if _, e := callback(q, "bound", "known"); e == nil {
		t.Fatal("accepted swapped client")
	}
	q.Set("error", "access_denied")
	if _, e := callback(q, "bound", ""); e == nil {
		t.Fatal("accepted denial")
	}
}
