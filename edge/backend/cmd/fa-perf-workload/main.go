package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/example/ksedge/internal/drivers"
	"github.com/example/ksedge/internal/files"
	"github.com/example/ksedge/internal/install"
	"github.com/example/ksedge/internal/pageaction"
)

var sink int

func main() {
	lsRaw := buildLS(4000)
	portableRaw := buildPortableStat(4000)
	lsaRaw := buildLSA(4000)
	tarRaw := buildTarList(10000)
	namesRaw := buildNames(10000)
	procRaw := buildProcesses(4000)
	subRaw, env := buildSubstitute(32, 20000)

	for i := 0; i < 40; i++ {
		sink += len(files.FAWorkloadParseLS(lsRaw))
		sink += len(files.FAWorkloadParsePortableStat(portableRaw))
		sink += len(pageaction.FAWorkloadParseLsOutput(lsaRaw))
	}
	for i := 0; i < 80; i++ {
		sink += int(pageaction.FAWorkloadParseTarListTotal(tarRaw))
		names, err := pageaction.FAWorkloadParseArchiveNameList(namesRaw)
		if err != nil {
			panic(err)
		}
		sink += len(names)
	}
	for i := 0; i < 40; i++ {
		sink += len(drivers.FAWorkloadNormalizeJSON(procRaw))
	}
	for i := 0; i < 10; i++ {
		sink += len(install.FAWorkloadSubstitute(subRaw, env))
	}
	fmt.Println("sink", sink)
}

func buildLS(n int) []byte {
	var b strings.Builder
	b.Grow(n * 64)
	for i := 0; i < n; i++ {
		if i%5 == 0 {
			fmt.Fprintf(&b, "drwxr-xr-x 2 root root 4096 170000%04d dir-%06d\n", i%10000, i)
		} else {
			fmt.Fprintf(&b, "-rw-r--r-- 1 root root %d 170000%04d file-%06d with space.txt\n", 1024+i, i%10000, i)
		}
	}
	return []byte(b.String())
}

func buildPortableStat(n int) []byte {
	var b strings.Builder
	b.Grow(n * 80)
	for i := 0; i < n; i++ {
		if i%5 == 0 {
			fmt.Fprintf(&b, "drwxr-xr-x|4096|170000%04d|directory|/data/dir-%06d\n", i%10000, i)
		} else {
			fmt.Fprintf(&b, "-rw-r--r--|%d|170000%04d|regular file|/data/file-%06d.txt\n", 1024+i, i%10000, i)
		}
	}
	return []byte(b.String())
}

func buildLSA(n int) string {
	var b strings.Builder
	b.Grow(n * 80)
	for i := 0; i < n; i++ {
		if i%5 == 0 {
			fmt.Fprintf(&b, "drwxr-xr-x 2 root root 4096 Jan 01 2024 dir-%06d\n", i)
		} else {
			fmt.Fprintf(&b, "-rw-r--r-- 1 root root %d Jan 01 2024 file-%06d with space.txt\n", 1024+i, i)
		}
	}
	return b.String()
}

func buildTarList(n int) string {
	var b strings.Builder
	b.Grow(n * 64)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "-rw-r--r-- user/group %d 2024-01-01 00:00 server/world/region/r.%d.mca\n", 100+i, i)
	}
	return b.String()
}

func buildNames(n int) string {
	var b strings.Builder
	b.Grow(n * 48)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "server/world/region/r.%d.mca\n", i)
	}
	return b.String()
}

func buildProcesses(n int) string {
	var b strings.Builder
	b.Grow(n * 160)
	b.WriteString("[")
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"pid":%d,"cmd":"java -Xmx1024M -jar server.jar nogui --world world-%d","name":"java","cpu":0,"mem":3,"rss":123456789,"user":"container"}`, 100+i, i)
	}
	b.WriteString("]")
	return b.String()
}

func buildSubstitute(keys, reps int) (string, map[string]string) {
	env := make(map[string]string, keys)
	var b strings.Builder
	for k := 0; k < keys; k++ {
		name := "VAR_" + strconv.Itoa(k)
		env[name] = strings.Repeat("v", 16) + strconv.Itoa(k)
	}
	b.Grow(reps * 64)
	for i := 0; i < reps; i++ {
		k := "VAR_" + strconv.Itoa(i%keys)
		fmt.Fprintf(&b, "run --flag={{%s}} --path=${%s} --arg=$(%s) # %d\n", k, k, k, i)
	}
	return b.String(), env
}
