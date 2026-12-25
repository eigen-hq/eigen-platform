// Command helpers holds the platform's smaller programs that share its
// packages and its cluster client. They stay apart from the operator and the
// API, whose packages would cost each of them memory.
package main

import (
	"github.com/eigen-hq/eigen-platform/internal/program"
	"github.com/eigen-hq/eigen-platform/internal/program/agent"
	"github.com/eigen-hq/eigen-platform/internal/program/connector"
	"github.com/eigen-hq/eigen-platform/internal/program/filescan"
	"github.com/eigen-hq/eigen-platform/internal/program/hostports"
	"github.com/eigen-hq/eigen-platform/internal/program/mailgate"
	"github.com/eigen-hq/eigen-platform/internal/program/source"
)

func main() {
	program.Start(map[string]func(){
		"agent": agent.Main, "connector": connector.Main, "filescan": filescan.Main,
		"hostports": hostports.Main, "mailgate": mailgate.Main, "source": source.Main,
	})
}
