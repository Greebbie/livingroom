// Command faketickets runs the fake ticket service for trying out packs/zh/penny
// offline. It is a development helper and not part of what ships.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/Greebbie/livingroom/internal/faketickets"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9000", "listen address")
	fault := flag.String("fault", "", "create-then-hang, late-create, drop, forbidden, lookup-down, lookup-loose, accept-no-save")
	times := flag.Int("times", 1, "how many creates the fault applies to, -1 for all")
	flag.Parse()
	s := faketickets.New()
	s.Inject(faketickets.Fault(*fault), *times)
	fmt.Printf("fake tickets on http://%s\n", *addr)
	log.Fatal(http.ListenAndServe(*addr, s))
}
