// CPU profile of the same store-backed planner projection used by HTTP GET.
package main

import (
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp"
	"github.com/vinayprograms/karya/internal/pp/store"
	"os"
	"runtime/pprof"
	"time"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	s, err := store.Open(cfg)
	if err != nil {
		panic(err)
	}
	defer s.Close()
	reader := pp.NewStoreReader(s, cfg)
	projects, err := reader.Projects()
	if err != nil {
		panic(err)
	}
	var id string
	for _, p := range projects {
		if p.Title == "Launch" {
			id = p.ID
		}
	}
	if id == "" {
		panic("missing Launch fixture")
	}
	f, err := os.Create(os.Args[1])
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := pprof.StartCPUProfile(f); err != nil {
		panic(err)
	}
	defer pprof.StopCPUProfile()
	day := time.Date(2026, 2, 1, 0, 0, 0, 0, time.Local)
	for i := 0; i < 15; i++ {
		if _, err := reader.Project(id, day, day); err != nil {
			panic(err)
		}
	}
}
