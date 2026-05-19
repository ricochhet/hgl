package main

import (
	"flag"
	"fmt"
	"log"
	"os"
)

var (
	name        = "hgl"
	buildDate   string
	gitHash     string
	buildOn     string
	versionFlag bool
)

func version() {
	log.Printf("%s-%s\n", name, gitHash)
	log.Printf("Build date: %s\n", buildDate)
	log.Printf("Build on: %s\n", buildOn)
	os.Exit(0)
}

func usage() {
	fmt.Println("Run without -h or -version flags to start.")
	flag.PrintDefaults()
	fmt.Println("\nCommands:")

	for _, c := range commands {
		fmt.Printf("  %s\n", c.usage())
	}
}

func main() {
	flag.BoolVar(&versionFlag, "version", false, "show version")
	flag.BoolVar(&versionFlag, "v", false, "show version")

	flag.Usage = usage

	flag.Parse()

	if versionFlag {
		version()
	}

	args := flag.Args()
	if len(args) == 0 {
		log.Fatal("no command specified")
	}

	commands := register(commands)
	cmdName, cmdArgs := args[0], args[1:]

	cmd, ok := commands[cmdName]
	if !ok {
		log.Fatalf("unknown command: %s", cmdName)
	}

	if len(cmdArgs) < cmd.minArgs {
		log.Fatalf("usage: %s", cmd.usage())
	}

	if err := cmd.run(cmdArgs); err != nil {
		log.Fatalf("%s: %v", cmd.name, err)
	}
}

var commands = []command{
	{"decodeidx", 2, "<input.idx> <output.json>", decodeidxCmd},
	{"encodeidx", 2, "<input.json> <output.idx>", encodeidxCmd},
	{"unpack", 3, "<index.idx> <patch.dat> <output_dir>", unpackCmd},
	{"pack", 3, "<index.idx> <input_dir> <output.dat>", packCmd},
	{"packwithidx", 3, "<input_dir> <output.idx> <output.dat>", packwithidxCmd},
	{"unpackfromfile", 2, "<manifest.json> <output_dir>", unpackfromfileCmd},
}
