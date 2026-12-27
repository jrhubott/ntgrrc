
# ntgrrc (Netgear Remote Control) CHANGELOG

## v0.17.1

* Fix commands failing with "EOF" on the GS305E, which now and then drops a connection without answering. ntgrrc already repeated dropped reads, but not dropped form posts, which the GS305E, GS105PE and GS308E also need to read VLAN memberships, so "vlan settings" and "vlan set" often failed
* After a dropped post, "vlan set", "vlan delete", "vlan pvid", "igmp set" and, on the GS308E, GS105PE and GS305E, "port set" read the switch again and send only what is still missing. The post is never repeated blindly: on these switches the form that shows a VLAN also saves the shown VLAN's membership, so a repeat could save one VLAN's ports to another

Reading was tested on a real GS305E (firmware V1.0.0.16) through several dropped connections. Recovering from a drop during a change was tested only against a simulated switch, and only for the VLAN commands.

----

## v0.17.0

* Add "system firmware-check": compares the switch's firmware with the newest firmware Netgear has published for its model (GS305EP(P), GS308EP(P), GS308E, GS105PE, GS305E) and links the release notes. Netgear has no API for this, so the list is built into ntgrrc (checked 2026-12-17); it warns that the GS30xEP's 2.0.0.10/2.0.0.11 releases add a management VLAN that can limit web UI access to VLAN 1 ports. ntgrrc never downloads or installs firmware
* "port statistics", "port locate", "igmp settings", "igmp set", "system backup" and "system reboot" work on the GS308E (tested with firmware V1.00.10EN). Its counters are 32 bits, its IGMP page has no static router port (so "--router-port" is refused there) and its configuration file starts with "FMv6". Reading was tested on a real GS308E; "igmp set" and "system reboot" only against a simulated switch

----

## v0.16.1

* Add GS305E support (tested with firmware V1.0.0.16): it has the GS105PE's web UI plus port names, so "login" recognizes it from its login page and the same commands work, including "port set --name". "port set" sends a port's name with its speed and flow control, as the switch's web UI does, so changing those keeps the name
* "vlan mode" works on the GS308E, GS105PE and GS305E: it disables the current mode on its page, then enables the new one, as their web UI does
* "vlan settings", "vlan set" and "vlan delete" on the GS308E, GS105PE and GS305E build their requests from the switch's own form, whose fields differ between these models; the GS305E names the shown VLAN only in its VLAN drop-down
* "system backup" checks that the switch's answer is a configuration file (it starts with "NG"); a switch without the backup page made it save a 2-byte file and report success
* "port locate" warns when a target is reached through a VPN or other tunnel interface. The switch then counts the tunnel's packets instead of the burst, so the result can name the same port, such as the uplink, for every device; run it on a computer connected to the switch's network. The v0.16.0 test over a VPN was affected by this, so its results did not show where the devices are
* "port locate --verbose" prints how much each port sent and received during the measurement
* The README's "port locate" example and limits are corrected: it needs a computer on the switch's network, not a VPN connection

----

## v0.16.0

* Add "port locate --address SWITCH TARGET...", which finds the port a device is on: it sends the device a burst of UDP datagrams and reports the port whose "Bytes Sent" counter grew by about the burst, how sure the match is (ratio and margin over the second-best port, or "unsure"), and the uplink the burst came in on. Options set the burst (--count, --size, --bytes), repeat it and use the median (--repeat), pace it (--rate, default 5 Mbit/s), cap it (--max-bytes, default 5 MB per target), and show the plan without sending (--dry-run). It only reads the switch. Supported on GS305EP(P), GS308EP(P) and GS105PE
* The README explains how "port locate" works and its limits: other traffic adds noise, a device behind another switch shows that switch's port, and the device must be awake

"port locate" was tested on a GS308EP over a VPN.

----

## v0.15.0

* Add GS105PE support (tested with firmware V1.6.0.4): "login", "logout", "port settings", "port set", the VLAN commands except "vlan mode", "port statistics", "igmp settings", "igmp set", "system info", "system backup", "system reboot" and "debug-report". The GS105PE has no PoE ports, port names or VLAN names, so the "poe" commands and "--name" are refused
* "login" recognizes the GS105PE from its login page, because its root page is the same as the GS305EP(P)'s and GS308EP(P)'s
* Add "system info" for the GS308E

On the GS105PE, the read commands, "system backup" and "--dry-run" were tested on a real switch. "port set", the VLAN changes, "igmp set" and "system reboot" were tested only against a simulated switch.

----

## v0.14.0

New commands for GS305EP(P) and GS308EP(P):

* Add "system info", which shows the switch's name, model, firmware, MAC address, serial number and IP settings
* Add "system backup --file FILE", which saves the switch's configuration file (readable only by you) for restoring in the web UI
* Add "system reboot --yes", which restarts the switch; the session ends with the reboot, so log in again afterwards
* Add "port statistics", which shows bytes received and sent and CRC errors per port
* Add "igmp settings" and "igmp set" for IGMP snooping: on/off, its VLAN, blocking unknown multicast, IGMPv3 header validation and the static router port; "igmp set" supports "--dry-run"
* "debug-report" also includes the IP settings, port statistics and IGMP snooping pages

"system reboot" and "igmp set" are built from the switch's web page and tested against a simulated switch, not yet on a real one.

----

## v0.13.2

* Add "logout", which ends the session "login" created. The switches allow only a few sessions at a time ("The maximum number of sessions has been reached"), so scripts and Ansible playbooks should log out when they're done. On GS305EP(P) and GS308EP(P) it ends the session on the switch; on GS316EP(P) and GS308E it only removes ntgrrc's token, and the switch ends the session when it times out

----

## v0.13.1

* Fix "vlan settings" showing ports without a name as "unnamed" on GS30xEP switches; they now have an empty name, as in "port settings"
* Release checksum files (.sha256) name the file without a folder, so "shasum -a 256 -c" / "sha256sum -c" work next to the download
* Document the supported features of each switch family in the README

----

## v0.13.0

* Add VLAN commands: "vlan settings", "vlan set", "vlan delete", "vlan pvid" and "vlan mode" (GS30xEP and GS308E)
* Add GS308E support: login, VLANs, "port settings", "port set" and "debug-report" (the GS308E has no PoE, VLAN names or port names)
* Add a password file (~/.config/ntgrrc/passwords) and the NTGRRC_PASSWORD environment variable; "login" no longer waits for input without a terminal
* Make output safe for scripts and Ansible: data on stdout, logs and errors on stderr, exit code 0, 1, or 80 for invalid arguments
* "port set", "poe set" and the VLAN change commands change only what differs, report "changed" and the actions taken, and support "--dry-run"
* Retry a request when the switch drops the connection
* Fix "login" reporting success when the switch returned no session
* Fix "port set" giving every requested port the first port's name
* Fix "poe set" ignoring invalid values, and check power limits like the switch's web page (3-30 W, 3-15.4 W in 802.3af mode)
* Fix "poe cycle" printing nothing on GS30xEP switches
* Document the markdown and JSON output formats, and add the tested GS305EP, GS308EP and GS308E firmware

----

## v0.12.1

* Fix error using "poe cycle" (#91); many thanks to @demel42 for reporting and @davidk for fixing the issue.

----

## v0.12.0

* Add support to show and change POE settings
* Add show port status, when requesting port settings

----

## v0.11.0

* Add support poe reset (cycle power) for gs316xx (#70); many thanks to @electron1963 for testing and supporting this feature 
* Switch to Go v1.23

----

## v0.10.1

* added outputs to standard output by @oalfreda in #64

----

## v0.10.0

* Add support for GS316EP(P) models - this is still experimental, as only showing the settings and status works; many thanks to @jsanchez73 and @crypto-smoke for testing and supporting this feature
* Add new command `debug-report` to support contributing new models (and/or bug reports) from the users/community to the developers

----

## v0.9.2

* Fix issue #49 output a newline after successful login, or in promptForPassword

----

## v0.9.1

* Change "port status" to "port settings" and change JSON output to better indicate origin (#41)
* Check if port name parameter is passed before modifying port name (#39)

----

## v0.9.0

* Allow ntgrrc to manipulate port settings (#38)

----

## v0.8.4

* Add port name field to output (#35)
* Fix port indexing when a port name was also defined (#34)

----

## v0.8.3

* update permissions for creation of token directory (#30)

----

## v0.8.2

* Use "-d" to specify a directory to store the login token (#29)
* Add a flag to set the PoE Longer Detection Time flag (#28)

----

## v0.8.1

* CHANGE: using "-v" parameter instead of "-d" for verbose output
* CHANGE: using OS specific temp-directory (typically $TMP or %TEMP%) to store login token (see #17) - thank you for your contribution @Sylensky
* fix the Windows build

----

## v0.8.0

* CHANGE: using "-v" parameter instead of "-d" for verbose output
* CHANGE: using OS specific temp-directory (typically $TMP or %TEMP%) to store login token (see #17) - thank you for your contribution @Sylensky

----

## v0.7.1

* add prompt for a password if not specified via command line argument (see #9)
* fixes in Github Actions to cover compiler errors earlier

----

## v0.6.0

* add new command for power cycling ports (see #10) - thank you for your contribution @davidk

----

## v0.5.1

* add support for JSON response format (alternative to Markdown) (issue #5)

----

## v0.?.?

* change using Go '1.20'

----

## v0.5.0

* add feature to set/change PoE settings at/to the switch (issue #2) thank you for your contribution @davidk
* add show help when no parameter given (issue #6)
* add more help description and --help-all flag (issue #7)
* change using Go 1.19

----

## v0.4.0

* add print POW status and settings as Markdown table, looks better and potentially could be rendered to HTML
* change, minor rename in table header "Temperature" -> "Temp."

----

## v0.3.1

* fix version information in the binaries

----

## v0.3.0

* support logins to multiple host at one moment in time

----

## v0.2.0

* show POE port settings
* fix detection of not logged in

----

## v0.1.0

* POE status of GS305EP switches can be shown

----

## v0.0.5

* testing 

----
