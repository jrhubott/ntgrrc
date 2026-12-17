package main

import (
	"fmt"
	"github.com/alecthomas/kong"
	"os"
)

type GlobalOptions struct {
	Verbose      bool
	Quiet        bool
	OutputFormat OutputFormat
	TokenDir     string
	model        NetgearModel
	token        string
}

var cli struct {
	HelpAll      HelpAllFlag  `help:"advanced/full help"`
	Verbose      bool         `help:"verbose log messages" short:"v"`
	Quiet        bool         `help:"no log messages" short:"q"`
	OutputFormat OutputFormat `help:"what output format to use [md, json]" enum:"md,json" default:"md" short:"f"`
	TokenDir     string       `help:"directory to store login tokens" default:"" short:"d"`

	Version   VersionCommand     `cmd:"" name:"version" help:"show version"`
	Login     LoginCommand       `cmd:"" name:"login" help:"create a session for further commands (requires admin console password)"`
	Logout    LogoutCommand      `cmd:"" name:"logout" help:"end the session created by login; the switches allow only a few sessions at a time"`
	Poe       PoeCommand         `cmd:"" name:"poe" help:"show POE status or change the configuration"`
	Port      PortCommand        `cmd:"" name:"port" help:"show port status or change the configuration for a port"`
	Vlan      VlanCommand        `cmd:"" name:"vlan" help:"show or change VLAN configuration"`
	Igmp      IgmpCommand        `cmd:"" name:"igmp" help:"show or change IGMP snooping (GS305EP(P), GS308EP(P))"`
	System    SystemCommand      `cmd:"" name:"system" help:"show switch information, back up the configuration or reboot (GS305EP(P), GS308EP(P))"`
	ShowDebug DebugReportCommand `cmd:"" name:"debug-report" help:"show information from the switch communication, useful for supporting development and bug fixes"`
}

func main() {
	// If running without any extra arguments, default to the --help flag
	if len(os.Args) < 2 {
		os.Args = append(os.Args, "--help")
	}

	options := kong.Parse(&cli,
		kong.UsageOnError(),
		kong.ConfigureHelp(kong.HelpOptions{
			Compact:             true,
			NoExpandSubcommands: true,
		}),
	)

	err := options.Run(&GlobalOptions{
		Verbose:      cli.Verbose,
		Quiet:        cli.Quiet,
		OutputFormat: cli.OutputFormat,
		TokenDir:     cli.TokenDir,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err.Error())
		os.Exit(1)
	}
}
