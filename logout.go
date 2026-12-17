package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

type LogoutCommand struct {
	Address string `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
}

// Run ends the session that login created. The switches allow only a few sessions at a time ("maximum number of
// sessions reached"), so scripts should log out when they're done. Without a stored session it does nothing.
func (logout *LogoutCommand) Run(args *GlobalOptions) error {
	tokenFile := tokenFilename(args.TokenDir, logout.Address)
	if _, err := os.Stat(tokenFile); errors.Is(err, fs.ErrNotExist) {
		if args.Verbose {
			fmt.Fprintln(os.Stderr, "no session stored for "+logout.Address)
		}
		return nil
	}

	model, _, err := readTokenAndModel2GlobalOptions(args, logout.Address)
	if err != nil {
		// a token file from an older ntgrrc version, or with an unknown model: there's no session to end
		return removeToken(args, tokenFile)
	}

	if isModel30x(model) && model != GS308E {
		err = logoutWithLogoutCgi(args, model, logout.Address)
		if err != nil {
			return err // keep the token, so logout can be tried again
		}
	} else if !args.Quiet {
		fmt.Fprintf(os.Stderr, "ntgrrc can't log out of the %s yet; it forgot its session, which the switch ends when it times out\n", model)
	}
	return removeToken(args, tokenFile)
}

// logoutWithLogoutCgi does what the web page's "Log out" button does: a POST on the GS30xEP, a link (GET) on the
// GS105PE and GS305E. The GS30xEP closes the connection without answering, so a dropped connection means success.
func logoutWithLogoutCgi(args *GlobalOptions, model NetgearModel, host string) error {
	url := fmt.Sprintf("http://%s/logout.cgi", host)
	var err error
	if isClassicCgiUI(model) {
		_, err = requestPage(args, host, url)
	} else {
		_, err = postPage(args, host, url, "")
	}
	if err != nil && !isDroppedConnection(err) {
		return fmt.Errorf("logout failed: %w", err)
	}
	return nil
}

func removeToken(args *GlobalOptions, tokenFile string) error {
	if args.Verbose {
		fmt.Fprintln(os.Stderr, "removing login token "+tokenFile)
	}
	err := os.Remove(tokenFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
