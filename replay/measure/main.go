package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"time"
)

func main() {
	label := os.Args[1]
	fmt.Println("engine,processes,sample,events,elapsed_ms,events_per_sec,max_child_rss_bytes,binary_bytes")
	for _, n := range []int{1, 4} {
		for sample := 0; sample <= 5; sample++ {
			for j := 0; j < 2; j++ {
				engine, path := "go-control", "./control"
				if (sample+j)%2 != 0 {
					engine, path = label, "./candidate"
				}
				info, e := os.Stat(path)
				if e != nil {
					panic(e)
				}
				rss := make([]int64, n)
				var group sync.WaitGroup
				start := time.Now()
				for i := range n {
					group.Add(1)
					go func() {
						defer group.Done()
						cmd := exec.Command(path)
						cmd.Stderr = os.Stderr
						if e := cmd.Run(); e != nil {
							panic(e)
						}
						rss[i] = cmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss
					}()
				}
				group.Wait()
				elapsed := time.Since(start)
				var peak int64
				for _, v := range rss {
					peak = max(peak, v)
				}
				if runtime.GOOS == "linux" {
					peak *= 1024
				}
				if sample > 0 {
					fmt.Printf("%s,%d,%d,%d,%.3f,%.0f,%d,%d\n", engine, n, sample, n*10000, float64(elapsed)/1e6, float64(n*10000)/elapsed.Seconds(), peak, info.Size())
				}
			}
		}
	}
}
