// Copyright 2026 Alexandre Mahdhaoui
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmdutil

import (
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"
)

var oneEndAtATime sync.Mutex

func EndWithEveryChildAtASignal() (listenNoMore func()) {
	received := make(chan os.Signal, 1)
	signal.Notify(received, stopSignals()...)

	noMore, listened := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(listened)

		select {
		case stop := <-received:
			endWithEveryChild(stop.(syscall.Signal))
		case <-noMore:
		}

		select {
		case stop := <-received:
			endWithEveryChild(stop.(syscall.Signal))
		default:
		}
	}()

	return func() {
		signal.Stop(received)
		close(noMore)
		<-listened
	}
}

func endWithEveryChild(stop syscall.Signal) {
	oneEndAtATime.Lock()

	endPrograms(programsBelow(os.Getpid()))
	signal.Reset(stop)
	_ = syscall.Kill(os.Getpid(), stop)

	select {}
}

func endPrograms(programs []int) {
	for _, program := range programs {
		_ = syscall.Kill(program, syscall.SIGTERM)
	}

	for limit := time.Now().Add(timeToEndAfterACancel); time.Now().Before(limit); time.Sleep(pauseBetweenTwoLooks) {
		if !slices.ContainsFunc(programs, Runs) {
			return
		}
	}

	for _, program := range programs {
		if Runs(program) {
			_ = syscall.Kill(program, syscall.SIGKILL)
		}
	}
}

func programsBelow(process int) []int {
	descriptions, _ := filepath.Glob("/proc/[0-9]*/stat")
	children := map[int][]int{}

	for _, description := range descriptions {
		if found := readProcess(description); !found.ended {
			children[found.parent] = append(children[found.parent], found.id)
		}
	}

	below := slices.Clone(children[process])
	for i := 0; i < len(below); i++ {
		below = append(below, children[below[i]]...)
	}

	return below
}
