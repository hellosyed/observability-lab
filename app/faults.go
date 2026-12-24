package main

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
)

// The faults that can be switched on. The shop keeps the switch and passes the
// name on in a header, so that one request breaks the whole lab.
const (
	faultHeader = "X-Lab-Fault"

	faultExpiredCert = "expired-cert"
	faultSlowQuery   = "slow-query"
	faultChattyShop  = "chatty-shop"
)

var faultCauses = map[string]string{
	faultExpiredCert: "payments: the certificate for the amex network has expired, so every amex charge fails",
	faultSlowQuery:   "stock: carts with a tent miss the index, so the query scans the whole table",
	faultChattyShop:  "shop: it reserves the items of a cart one by one, and not in one call",
}

func faultNames() []string {
	names := make([]string, 0, len(faultCauses))
	for name := range faultCauses {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func hasFault(r *http.Request, name string) bool { return r.Header.Get(faultHeader) == name }

type faultSwitch struct{ name atomic.Value }

func (f *faultSwitch) active() string {
	name, _ := f.name.Load().(string)
	return name
}

func (f *faultSwitch) get(w http.ResponseWriter, _ *http.Request) {
	if name := f.active(); name != "" {
		_, _ = fmt.Fprintf(w, "%s\n%s\n", name, faultCauses[name])
		return
	}
	_, _ = fmt.Fprintln(w, "No fault is on.")
}

// put switches a fault on. With the name random it doesn't say which one.
func (f *faultSwitch) put(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name == "random" {
		names := faultNames()
		f.name.Store(names[rand.IntN(len(names))])
		_, _ = fmt.Fprintln(w, "Something is broken now.")
		return
	}
	if _, ok := faultCauses[name]; !ok {
		http.Error(w, "unknown fault, use random or one of: "+strings.Join(faultNames(), ", "), http.StatusNotFound)
		return
	}
	f.name.Store(name)
	_, _ = fmt.Fprintln(w, "The fault is on.")
}

func (f *faultSwitch) clear(w http.ResponseWriter, _ *http.Request) {
	f.name.Store("")
	_, _ = fmt.Fprintln(w, "All faults are off.")
}
