package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// largest is an answer that remembers the most it was asked for at once.
type largest struct {
	io.ReadCloser
	most *int
}

func (l largest) Read(p []byte) (int, error) {
	*l.most = max(*l.most, len(p))
	return l.ReadCloser.Read(p)
}

type watched struct{ most int }

func (w *watched) RoundTrip(r *http.Request) (*http.Response, error) {
	res, err := http.DefaultTransport.RoundTrip(r)
	if err == nil {
		res.Body = largest{res.Body, &w.most}
	}
	return res, err
}

// TestReadsInSteps fetches a large file and a large page. Neither may be read megabytes at a time.
func TestReadsInSteps(t *testing.T) {
	file := bytes.Repeat([]byte("sealed"), 5<<20)
	cut := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/items" {
			json.NewEncoder(w).Encode(map[string]any{"items": []Item{{ID: "large", Blob: file[:12<<20]}}})
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(file)))
		if cut {
			w.Write(file[:len(file)/2])
			panic(http.ErrAbortHandler)
		}
		w.Write(file)
	}))
	defer server.Close()
	c, w := New(server.URL, "token"), &watched{}
	c.http.Transport, c.files.Transport = w, w
	if got, err := c.File(t.Context(), "id"); err != nil || !bytes.Equal(got, file) {
		t.Errorf("the file has %d bytes, %v", len(got), err)
	}
	if p, err := c.Pull(t.Context(), 0); err != nil || len(p.Items) != 1 || !bytes.Equal(p.Items[0].Blob, file[:12<<20]) {
		t.Errorf("the page has %d items, %v", len(p.Items), err)
	}
	if w.most == 0 || w.most > 64<<10 {
		t.Errorf("up to %d bytes were read at once", w.most)
	}
	cut = true
	if got, err := c.File(t.Context(), "id"); err == nil {
		t.Errorf("a file that was cut off passes for one of %d bytes", len(got))
	}
}

func TestReasons(t *testing.T) {
	type reasons struct{ unauthorized, deleted, signedOut, other, wrong, noSession, unsupported bool }
	for _, c := range []struct {
		status int
		body   string
		want   reasons
	}{
		{401, `{"code":"unauthorized","message":"m"}`, reasons{unauthorized: true}},
		{401, `{"code":"account_deleted","message":"m"}`, reasons{unauthorized: true, deleted: true}},
		{401, `{"code":"signed_out","message":"m"}`, reasons{unauthorized: true, signedOut: true}},
		{409, `{"code":"other_account","message":"m"}`, reasons{other: true}},
		{409, `{"code":"restored","message":"m"}`, reasons{}},
		{403, `{"code":"wrong_password","message":"m"}`, reasons{wrong: true}},
		{404, `{"code":"no_session","message":"m"}`, reasons{noSession: true}},
		{404, "404 page not found\n", reasons{unsupported: true}},
		{405, "Method Not Allowed\n", reasons{unsupported: true}},
		{500, `account_deleted`, reasons{}},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			io.WriteString(w, c.body)
		}))
		_, err := New(server.URL, "").Devices(t.Context())
		server.Close()
		if got := (reasons{IsUnauthorized(err), AccountDeleted(err), SignedOut(err), OtherAccount(err), WrongPassword(err), NoSession(err), Unsupported(err)}); got != c.want {
			t.Errorf("%d %s gives %+v", c.status, c.body, got)
		}
	}
	for _, err := range []error{nil, context.Canceled, errors.New("404")} {
		if IsUnauthorized(err) || AccountDeleted(err) || Unsupported(err) {
			t.Errorf("%v says more than it does", err)
		}
	}
}
