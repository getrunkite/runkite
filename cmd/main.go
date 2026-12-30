// Runkite control plane CLI entrypoint.
// Dispatches to subcommands using os.Args.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "dev":
		cmdDev(os.Args[2:])
	case "run", "serve":
		cmdServe(os.Args[2:])
	case "healthcheck":
		os.Exit(runHealthcheck(os.Args[2:], os.Stderr))
	case "db":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: runkite db <upgrade|downgrade|reset>")
			os.Exit(1)
		}
		switch os.Args[2] {
		case "upgrade":
			cmdDBUpgrade(os.Args[3:])
		case "downgrade":
			cmdDBDowngrade(os.Args[3:])
		case "reset":
			cmdDBReset(os.Args[3:])
		default:
			fmt.Fprintf(os.Stderr, "unknown db command: %s\n", os.Args[2])
			os.Exit(1)
		}
	case "vector":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: runkite vector <upgrade|downgrade>")
			os.Exit(1)
		}
		switch os.Args[2] {
		case "upgrade":
			cmdVectorUpgrade(os.Args[3:])
		case "downgrade":
			cmdVectorDowngrade(os.Args[3:])
		default:
			fmt.Fprintf(os.Stderr, "unknown vector command: %s\n", os.Args[2])
			os.Exit(1)
		}
	case "agents":
		if len(os.Args) < 3 || os.Args[2] == "list" {
			cmdAgentsList(os.Args[2:])
		} else {
			fmt.Fprintf(os.Stderr, "unknown agents command: %s\n", os.Args[2])
			os.Exit(1)
		}
	case "policy":
		if len(os.Args) < 3 || os.Args[2] != "test" {
			fmt.Fprintln(os.Stderr, "Usage: runkite policy test -f fixtures.json")
			os.Exit(2)
		}
		cmdPolicyTest(os.Args[3:])
	case "sim":
		cmdSim(os.Args[2:])
	case "version":
		cmdVersion()
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`Usage: runkite <command> [options]

Commands:
  dev             Start control plane in development mode (auto-discovers agents)
  run, serve      Start control plane in production mode
  healthcheck     Check readiness over HTTP on the local loopback interface
  db upgrade      Apply pending numbered schema migrations
  db downgrade    Roll back the most recently applied migration
  db reset        Reset database (truncate/recreate + upgrade to latest)
  vector upgrade  Apply pending vector-store schema migrations (pgvector numbered; others = Init)
  vector downgrade  Roll back one pgvector migration (not supported for Qdrant/Weaviate/Pinecone)
  agents list     List registered agents from config
  policy test     Check static policy fixtures offline
  sim             Replay fixture YAML against a live plane
  version         Print version info
  help            Show this help message

Use "runkite <command> --help" for more information about a command.
`)
}
