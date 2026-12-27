# ntgrrc

ntgrrc (Netgear Remote Control) a command line (CLI) tool to manage Netgear managed plus switches 300 series.

Since Netgear does not offer a REST API, this tool uses web scraping techniques to
manage configuration and show status of the switch.

This tool is still very limited in its features and more testers and **contributors
are very welcome**.

### Build Status

[![go test](https://github.com/nitram509/ntgrrc/actions/workflows/go-test.yml/badge.svg)](https://github.com/nitram509/ntgrrc/actions/workflows/go-test.yml)
[![codecov](https://codecov.io/gh/nitram509/ntgrrc/branch/main/graph/badge.svg?token=8LVPP8JVKY)](https://codecov.io/gh/nitram509/ntgrrc)

### Supported firmware versions

A green tick means it was successfully tested. 

| Firmware   | GS305EP(P) | GS308EP  | GS308EPP | GS316EP(P) | GS308E | GS105PE | GS305E |
|------------|------------|----------|----------|------------|--------|---------|--------|
| V1.0.0.8   | ✅          | (likely) | ✅        | -          | -      | -       | -      |
| v1.0.0.10  | ✅          | (likely) | ✅        | -          | -      | -       | -      |
| V1.0.1.1   | (likely)   | ✅        | (likely) | -          | -      | -       | -      |
| V1.0.1.4   | ✅          | -        | -        | -          | -      | -       | -      |
| V1.0.3.4   | -          | -        | -        | ✅          | -      | -       | -      |
| V1.0.3.7   | -          | -        | -        | ✅          | -      | -       | -      |
| V1.0.4.4   | -          | -        | -        | ✅          | -      | -       | -      |
| V2.0.0.5   | -          | ✅        | -        | -          | -      | -       | -      |
| V2.0.0.11  | -          | -        | ✅        | -          | -      | -       | -      |
| V1.00.10EN | -          | -        | -        | -          | ✅      | -       | -      |
| V1.6.0.4   | -          | -        | -        | -          | -      | ✅       | -      |
| V1.0.0.16  | -          | -        | -        | -          | -      | -       | ✅      |

The GS308E is a "Plus" switch without PoE; ntgrrc supports its port, VLAN, IGMP and system commands.
The GS105PE is a "Plus" switch that is itself powered by PoE and has no PoE ports. It has the same older web UI as
the GS308E, so ntgrrc supports the same port and VLAN commands on it, and more (see below).
The GS305E is a "Plus" switch without PoE with the same web UI as the GS105PE, plus port names; ntgrrc supports
the same commands on it, and sets port names too.

Legend: \
✅ = successfully tested \
`-`  = not available \

### Supported features

What ntgrrc can do on each switch family:

| Command                          | GS305EP(P), GS308EP(P) | GS316EP(P) | GS308E | GS105PE | GS305E |
|----------------------------------|------------------------|------------|--------|---------|--------|
| ```login```                      | ✅                      | ✅          | ✅      | ✅       | ✅      |
| ```logout```                     | ✅                      | ✅ ⁵        | ✅ ⁵    | ✅       | ✅      |
| ```port settings```              | ✅                      | ✅          | ✅      | ✅       | ✅      |
| ```port set``` (name)            | ✅                      | ✅          | ❌ ¹    | ❌ ¹     | ✅ ⁶    |
| ```port set``` (speed, rate limits, flow control) | ✅     | ✅          | ✅      | ✅ ⁶     | ✅ ⁶    |
| ```poe status```, ```poe settings``` | ✅                  | ✅          | ❌ ²    | ❌ ²     | ❌ ²    |
| ```poe set```, ```poe cycle```   | ✅                      | ✅          | ❌ ²    | ❌ ²     | ❌ ²    |
| ```vlan settings```              | ✅ ³                    | -          | ✅ ³    | ✅ ³     | ✅ ³    |
| ```vlan set```, ```vlan delete```, ```vlan pvid``` | ✅ ⁴  | -          | ✅ ⁴    | ✅ ⁴ ⁶   | ✅ ⁴ ⁶  |
| ```vlan mode```                  | ✅                      | -          | ✅ ⁷    | ✅ ⁷     | ✅ ⁷    |
| ```port statistics```            | ✅                      | -          | ✅ ⁸    | ✅       | ✅      |
| ```port locate```                | ✅                      | -          | ✅ ⁸    | ✅       | ✅      |
| ```igmp settings```, ```igmp set``` | ✅                   | -          | ✅ ⁶ ⁹  | ✅ ⁶     | ✅ ⁶    |
| ```system info```                | ✅                      | -          | ✅      | ✅       | ✅      |
| ```system backup```              | ✅                      | -          | ✅      | ✅       | ✅      |
| ```system reboot```              | ✅                      | -          | ✅ ⁶    | ✅ ⁶     | ✅ ⁶    |
| ```system firmware-check```      | ✅                      | -          | ✅      | ✅       | ✅      |
| ```debug-report```               | ✅                      | ✅          | ✅      | ✅       | ✅      |

✅ = supported, `-` = not supported by ntgrrc yet, ❌ = the switch doesn't have it

1. The GS308E and GS105PE have no port names (and no VLAN names). The GS305E has port names, but no VLAN names.
2. The GS308E, GS105PE and GS305E have no PoE ports.
3. Lists VLANs in Advanced 802.1Q mode, and shows that VLANs are off when they are disabled. In the other modes
   (port based, Basic 802.1Q) it shows only the mode.
4. Only in Advanced 802.1Q mode.
5. Removes ntgrrc's token; the switch ends the session when it times out.
6. Built from the GS105PE's and GS305E's pages, which match the GS308E's, and tested against a simulated switch.
   ```vlan set``` has changed a real GS305E; the rest has not yet changed a real GS105PE or GS305E (their settings
   were read from real ones).
7. Uses each mode's page in the switch's web UI, as the UI does; tested against a simulated switch, not yet changed on
   a real one (the mode was read from real ones).
8. The GS308E's counters are 32 bits and wrap at 4 GiB; ```port locate``` measures again when a counter wraps.
9. The GS308E has no static router port, so ```--router-port``` is refused.

The switches' web pages offer more than ntgrrc covers. On the GS30xEP, GS308E, GS105PE and GS305E, ntgrrc does
not (yet)
support,
among others:
changing the switch name and IP/DHCP settings, QoS, broadcast filtering, port mirroring, loop detection, cable tester,
link aggregation (GS30xEP), LEDs and power saving (GS30xEP), firmware upgrades, restoring a configuration backup,
and changing the password.

None of these switches can show an LLDP neighbor list or a MAC address table: they are "Plus" switches, which
don't offer either in their web pages, so ntgrrc can't read them. That needs a fully managed switch.
```port locate``` finds the port of a device another way, from the port statistics (see [port locate](#port-locate)).

## download & installation

This tool is build with the Go programming language
and pre-build binaries for Windows, Linux, and MacOSX are available for [download](https://github.com/nitram509/ntgrrc/releases).

Just download the fitting binary for your operating system and put it somewhere in your PATH.

## usage

### help

```shell
ntgrrc --help-all
```

<!-- MARKDOWN-AUTO-DOCS:START (CODE:src=./help.txt) -->
<!-- The below code snippet is automatically added from ./help.txt -->
```txt
Usage: ntgrrc <command> [flags]

Flags:
  -h, --help                  Show context-sensitive help.
      --help-all              advanced/full help
  -v, --verbose               verbose log messages
  -q, --quiet                 no log messages
  -f, --output-format="md"    what output format to use [md, json]
  -d, --token-dir=""          directory to store login tokens

Commands:
  version [flags]
    show version

  login --address=STRING [flags]
    create a session for further commands (requires admin console password)

  poe status --address=STRING
    show current PoE status for all ports

  poe settings --address=STRING
    show current PoE settings for all ports

  poe set --address=STRING --port=PORT,... [flags]
    set new PoE settings per each PORT number

  poe cycle --address=STRING --port=PORT,...
    power cycle one or more PoE ports

  port settings --address=STRING
    show switch port settings

  port set --address=STRING --port=PORT,... [flags]
    set properties for a port number

  debug-report --address=STRING [flags]
    show information from the switch communication, useful for supporting
    development and bug fixes

Run "ntgrrc <command> --help" for more information on a command.
```
<!-- MARKDOWN-AUTO-DOCS:END -->

### login

For better performance, **login first**.
The login action will store a token to a file called ```$TEMP/.config/ntgrrc/token-12345678```
and thus subsequent actions will use it and are authenticated.

Note: if you have multiple Netgear switches, ntgrrc **supports multiple parallel tokens**/sessions,
because the token file's name is derived from the provided ```--address``` device name.

```shell
ntgrrc login --address gs305ep --password secret
```

#### password file

To avoid typing passwords, put them in ```~/.config/ntgrrc/passwords```, one ```host=password``` line per switch.
The host must match the ```--address``` you pass to ```login```. A ```*``` host matches any switch not listed.
Lines starting with ```#``` are ignored.

```
# ~/.config/ntgrrc/passwords
192.168.0.22=secret
gs305ep=other secret
*=shared secret
```

The file must not be readable by other users (```chmod 600 ~/.config/ntgrrc/passwords```), otherwise ```login``` refuses it.
Use ```--password-file``` or the ```NTGRRC_PASSWORD_FILE``` environment variable to read another file.
A ```--password``` given on the command line wins over the file; without either, ```login``` prompts for the password.

### logout

The switches allow only a few sessions at a time, and refuse more with "The maximum number of sessions has been
reached". Each ```login``` opens a session that stays open until the switch times it out, so log out when you're done:

```shell
ntgrrc logout --address gs305ep
```

On the GS305EP(P) and GS308EP(P), ```logout``` ends the session on the switch, like the web page's "Log out" button,
and removes the token file; so do the GS105PE and GS305E. ntgrrc doesn't know yet how the GS316EP(P) and GS308E log out: there it removes only the
token file (and says so), and the switch ends the session when it times out. Without a stored session, ```logout```
does nothing.

### scripting and Ansible

ntgrrc is safe to call from scripts and automation such as Ansible:

* With ```--output-format=json```, stdout carries only the JSON document. Log messages (```-v```), warnings,
  the password prompt and errors go to stderr.
* The exit code is 0 on success and non-zero on any error.
* ```login``` never waits for input without a terminal: it takes the password from ```--password```,
  the ```NTGRRC_PASSWORD``` environment variable, or the password file, and fails with a clear error otherwise.

```yaml
- name: log in to the switch
  ansible.builtin.command: ntgrrc login --address {{ inventory_hostname }}
  environment:
    NTGRRC_PASSWORD: "{{ switch_password }}"  # e.g. from Ansible Vault
  no_log: true
  changed_when: false

- name: read the VLAN configuration
  ansible.builtin.command: ntgrrc --output-format=json vlan settings --address {{ inventory_hostname }}
  register: vlan_result
  changed_when: false

- name: use it
  ansible.builtin.debug:
    msg: "{{ (vlan_result.stdout | from_json).vlans }}"

- name: log out, so the switch doesn't run out of sessions
  ansible.builtin.command: ntgrrc logout --address {{ inventory_hostname }}
  changed_when: false
```

The change commands (```vlan set```, ```vlan delete```, ```vlan pvid```, ```vlan mode```, ```port set```,
```poe set```) compare the requested settings with the switch's current ones and change only what differs.
They report in their JSON whether they changed anything, and support ```--dry-run``` for Ansible's check mode:

```yaml
- name: VLAN 20 for IoT
  ansible.builtin.command: >-
    ntgrrc --output-format=json vlan set --address {{ inventory_hostname }}
    --vlan-id 20 --name IoT --tagged 1 --untagged 4
    {{ '--dry-run' if ansible_check_mode else '' }}
  check_mode: false
  register: vlan20
  changed_when: (vlan20.stdout | from_json).changed
```

### output formats

```--output-format``` (```-f```) selects ```md``` (default) or ```json```. Both go to stdout; log messages and
errors go to stderr. On an error, stdout stays empty, stderr gets one ```Error: ...``` line and the exit code is 1
(80 for invalid command line arguments).

#### md (markdown)

Tables for people to read. Read commands print one table (```vlan settings``` prints a ```VLAN mode: ...``` line,
then a VLAN table and a port table). Change commands first say what they did, then show the resulting settings:

```markdown
Changed:
- port 2: flow control Off -> On

| Port ID | Port Name | Speed | Ingress Limit | Egress Limit | Flow Control | Port Status | Link Speed |
|---------|-----------|-------|---------------|--------------|--------------|-------------|------------|
| 2       |           | Auto  | No Limit      | No Limit     | On           | AVAILABLE   | No Speed   |
```

The first line is ```Changed:```, ```Dry run, would change:``` (with ```--dry-run```) or ```No changes needed.```
(followed by no action lines). With ```--dry-run``` and without changes, the table shows the current settings.

#### json

One JSON object, on one line. Port and PoE tables are lists of objects whose keys are the markdown table's column
headers; all their values are strings:

```json
{"port_settings":[{"Port ID":"1","Port Name":"Uplink","Speed":"Auto","Ingress Limit":"No Limit","Egress Limit":"No Limit","Flow Control":"Off","Port Status":"UP","Link Speed":"1000M full"}]}
```

| command                     | JSON                                                                           |
|-----------------------------|--------------------------------------------------------------------------------|
| ```port settings```         | ```{"port_settings":[...]}```                                                  |
| ```poe status```            | ```{"poe_status":[...]}```                                                     |
| ```poe settings```          | ```{"poe_settings":[...]}```                                                   |
| ```poe cycle```             | ```{"poe_status":[...]}``` of the cycled ports                                 |
| ```vlan settings```         | ```{"vlan_mode":...,"vlans":[...],"ports":[...]}```, see below                 |
| ```port set```              | ```{"changed":...,"dry_run":...,"actions":[...],"port_settings":[...]}```      |
| ```poe set```               | ```{"changed":...,"dry_run":...,"actions":[...],"poe_settings":[...]}```       |
| ```vlan set/delete/pvid/mode``` | ```{"changed":...,"dry_run":...,"actions":[...],"vlan_mode":...,"vlans":[...],"ports":[...]}``` |

```changed``` and ```dry_run``` are booleans and ```actions``` is a list of strings (empty when nothing changes),
e.g. ```"port 2: flow control Off -> On"```. The ```port set``` and ```poe set``` tables hold the requested ports.

```vlan settings``` and the VLAN change commands use typed values:

```json
{"vlan_mode":"Advanced 802.1Q","vlans":[{"vlan_id":30,"name":"WAN_BACKUP","tagged_ports":[1],"untagged_ports":[8]}],"ports":[{"port_id":8,"port_name":"","pvid":30,"vlans":[30]}]}
```

Lists are never ```null```; a port's ```vlans``` lists the VLANs it is a member of. ```login```, ```logout``` and ```system reboot``` print nothing,
```version``` prints the version as plain text and ```debug-report``` prints raw switch responses.

### VLANs

Show the VLAN mode, each VLAN's tagged and untagged ports, and each port's PVID:

```ntgrrc vlan settings --address gs308ep```

```markdown
VLAN mode: Advanced 802.1Q

| VLAN ID | VLAN Name  | Tagged Ports | Untagged Ports |
|---------|------------|--------------|----------------|
| 1       | Default    |              | 1 2 3 4 5 6 7  |
| 30      | WAN_BACKUP | 1            | 8              |

| Port ID | Port Name | PVID | VLANs |
|---------|-----------|------|-------|
| 1       | Uplink    | 1    | 1, 30 |
| 8       | Starlink  | 30   | 30    |
```

On switches in Advanced 802.1Q VLAN mode (GS305EP(P), GS308EP(P), GS308E, GS105PE, GS305E), VLANs can be changed:

* ```vlan set --vlan-id N [--name NAME] [--tagged PORTS] [--untagged PORTS] [--exclude PORTS]``` creates the VLAN,
  or changes its name and membership. Only the listed ports change; the others keep their membership
  (or are not members, for a new VLAN).
* ```vlan delete --vlan-id N``` deletes a VLAN.
* ```vlan pvid --port PORTS --pvid N``` sets the VLAN for untagged traffic arriving on the ports.
* ```vlan mode --mode advanced-8021q``` switches the VLAN mode (```disabled```, ```basic-port```, ```advanced-port```,
  ```basic-8021q```, ```advanced-8021q```). The switch erases all VLAN settings when the mode changes, so leaving any
  mode other than ```disabled``` also needs ```--erase-vlan-config```. Turning on Advanced 802.1Q puts every port
  untagged in VLAN 1 with PVID 1.

Each prints what it changed (or that nothing needed changing) and the resulting configuration, and re-reads
the switch to confirm the change. If the switch drops the connection during a change, ntgrrc reads it again and
sends only what is still missing. ```--dry-run``` shows what would change without changing the switch.
To protect against cutting a port off, a change is refused when it would remove a port from the VLAN that is its
PVID, delete such a VLAN, set a PVID the port isn't a member of, or leave a VLAN without member ports.
Change the PVID first in those cases. Be careful with the port that connects you to the switch:
moving it to another VLAN can cut off access to the switch.

The GS308E, GS105PE and GS305E have no VLAN names, so ```--name``` is refused there. On these, VLANs are shown
and changed only in Advanced 802.1Q mode (in other modes ```vlan settings``` shows just the mode). Their web UI has
an Enable/Disable switch on each mode's page, so ```vlan mode``` first disables the current mode, then enables the
new one.

### system information, backup and reboot

These commands support the GS305EP(P), GS308EP(P), GS308E, GS105PE and GS305E.

```ntgrrc system info --address gs305ep``` shows the switch's name, model, firmware, MAC address, serial number and
IP settings:

```markdown
| Name             | Model   | Firmware | MAC Address       | Serial Number | DHCP | IP Address   | Subnet Mask   | Gateway     |
|------------------|---------|----------|-------------------|---------------|------|--------------|---------------|-------------|
| switch-courtyard | GS305EP | V1.0.1.4 | 00:11:22:33:44:55 | 4XX0000000001 | on   | 192.168.0.23 | 255.255.255.0 | 192.168.0.1 |
```

```ntgrrc system backup --address gs305ep --file gs305ep.cfg``` saves the switch's configuration to a file, which
the switch's web UI can restore. The file is created readable only by you, because a switch configuration can hold
sensitive settings. An existing file is overwritten. Back up before changing VLANs, so a mistake can be
undone.

```ntgrrc system reboot --address gs305ep --yes``` restarts the switch. Everything connected through the switch is
offline until it's back, about a minute later, so ```--yes``` is required. The session ends with the reboot:
log in again afterwards.

```ntgrrc system firmware-check --address gs305ep``` compares the switch's firmware with the newest firmware ntgrrc
knows of for its model, and links Netgear's release notes:

```markdown
| Model   | Installed | Newest Known | Status           | Release Notes                                                      | Note                                                                                                          |
|---------|-----------|--------------|------------------|--------------------------------------------------------------------|---------------------------------------------------------------------------------------------------------------|
| GS305EP | V1.0.1.4  | V2.0.0.10    | update available | https://kb.netgear.com/000070596/GS305EP-Firmware-Version-2-0-0-10 | adds a management VLAN: afterwards the web UI may only be reachable from ports in VLAN 1; list as of 2026-12-17 |
```

The status is ```up to date```, ```update available```, ```newer than known``` (ntgrrc's list is older than the
switch's firmware) or ```unknown``` (a model ntgrrc has no list for). Netgear has no API for firmware releases, so
the list is built into ntgrrc and is only as recent as your ntgrrc release; the Note says when it was last checked.
ntgrrc never downloads or installs firmware: read the release notes, back up the configuration
(```system backup```), and update through the switch's web UI. Netgear's firmware files differ between models, even
between a model and its "P" variant.

### port statistics

```ntgrrc port statistics --address gs308ep``` shows each port's byte counters and CRC errors (GS305EP(P),
GS308EP(P), GS308E, GS105PE, GS305E). CRC errors usually point to a bad cable or connector.

```markdown
| Port ID | Bytes Received | Bytes Sent    | CRC Error Packets |
|---------|----------------|---------------|-------------------|
| 1       | 152695570975   | 1225534387872 | 0                 |
| 2       | 1131877106680  | 33283034493   | 299               |
```

The counters keep counting until they're cleared in the switch's web UI.

### port locate

Without a MAC address table, ```port locate``` finds the port a device is on from the port statistics. For each
target it reads the counters, sends the target a burst of UDP datagrams (by default 1000 datagrams of 1400 bytes,
1.4 MB on the wire, to port 9), reads the counters again, and picks the port whose "Bytes Sent" grew most. The port
whose "Bytes Received" grew most is where the burst came in: the uplink towards the computer running ntgrrc.
It works on the switches that have ```port statistics``` (GS305EP(P), GS308EP(P), GS308E, GS105PE, GS305E). It only reads the
switch; the session from ```login``` is used for all reads, and ```logout``` works as usual afterwards.

```ntgrrc port locate --address gs308ep 192.168.0.50``` (more targets can follow) shows, for a device on port 3 of a
switch whose uplink is port 1:

```markdown
| Target       | Address      | Port | Bytes Sent (delta) | Burst Bytes | Ratio | Margin | Second-best Port | Uplink |
|--------------|--------------|------|--------------------|-------------|-------|--------|------------------|--------|
| 192.168.0.50 | 192.168.0.50 | 3    | 1446500            | 1446000     | 1.00  | 0.97   | 4                | 1      |
```

* **Ratio** is the port's "Bytes Sent" growth divided by the burst (datagrams plus their UDP, IP and Ethernet
  headers). About 1 is a clear match; other traffic on the port adds to it.
* **Margin** is the ratio minus the second-best port's ratio.
* **Port** is ```unsure``` when the ratio is below ```--min-ratio``` (default 0.8), or another port's "Bytes Sent"
  grew by more than half as much.

With ```--output-format json``` the rows come as ```{"port_locate":[{"Target":"...","Port":"1",...}]}```.

Options: ```--count``` and ```--size``` (or ```--bytes```) set the burst; ```--repeat N``` measures N times and uses
the median of each counter, which evens out bursts of other traffic; ```--rate``` (default 5 Mbit/s) paces the
burst; ```--max-bytes``` (default 5 MB) caps what is sent to each target over all repeats; ```--dry-run``` shows
what would be sent and reads the counters once, without sending anything. With ```--verbose``` it also prints how
much each port sent and received during the measurement.

Limits:

* The computer running ntgrrc must be connected to the switch's network and reach the target through this switch.
  A device behind another switch shows up on the port that leads to that switch.
* It doesn't work over a VPN: the switch then counts the tunnel's packets, which can name the same port (e.g. the
  uplink) for every device. ntgrrc warns when a target is reached through a VPN or other tunnel interface.
* The device must be on and awake, so its network port is up. Its firewall may drop the datagrams; that doesn't
  matter, because they cross the switch port anyway. UDP is used so no root rights are needed.
* Other traffic on the device's port adds noise, more so for a slow burst; ```--repeat``` helps against bursts of it.
* Datagrams lost on the way to the switch, e.g. over Wi-Fi, lower the ratio. When even the uplink got less
  than ```--min-ratio``` of the burst, ntgrrc says so; try a lower ```--rate```.
* A counter that was cleared or wrapped during a measurement makes ntgrrc measure once more.

### IGMP snooping

IGMP snooping sends multicast traffic (e.g. video streams) only to the ports that asked for it, instead of to every
port. These commands support the GS305EP(P), GS308EP(P), GS308E, GS105PE and GS305E. On the GS105PE and GS305E the
static router port can only be set while snooping is on, as in their web UI; the GS308E has no static router port.

```ntgrrc igmp settings --address gs308ep```

```markdown
| IGMP Snooping | VLAN ID | Block Unknown Multicast | Validate IGMPv3 Header | Static Router Port |
|---------------|---------|-------------------------|------------------------|--------------------|
| on            | 1       | off                     | off                    | none               |
```

```ntgrrc igmp set --address gs308ep``` changes the settings given; the others stay as they are:

* ```--snooping on|off``` turns IGMP snooping on or off.
* ```--vlan N``` sets the VLAN to snoop (1-4094). It works only while snooping is on, and only when the switch
  offers a VLAN (the ```VLAN ID``` column is empty otherwise).
* ```--block-unknown-multicast on|off``` drops multicast traffic for groups nobody joined.
* ```--validate-igmpv3-header on|off``` checks the IP header of IGMPv3 packets.
* ```--router-port PORT``` sets the static router port: a port number, ```any``` or ```none```. Use it when no
  device on the network sends IGMP queries.

Like the other set commands, it prints what changed and the resulting settings, re-reads the switch to confirm,
and ```--dry-run``` shows what would change without changing the switch.

### show port settings

Once a session is created, you can fetch port settings.

#### Settings 

The switch's port settings are printed in Markdown table format.
This means, separated by | (pipe) and optional suffixes with blanks.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc port settings --address gs305ep```

```markdown
| Port ID | Port Name | Speed | Ingress Limit | Egress Limit | Flow Control | Port Status | Link Speed |
|---------|-----------|-------|---------------|--------------|--------------|-------------|------------|
| 1       | XYZ       | Auto  | No Limit      | No Limit     | Off          | AVAILABLE   | No Speed   |
| 2       |           | Auto  | No Limit      | No Limit     | On           | CONNECTED   | 100M Half  |
| 3       |           | Auto  | No Limit      | No Limit     | On           | DISABLED    | No Speed   |
| 4       |           | Auto  | 1 Mbit/s      | No Limit     | On           | AVAILABLE   | No Speed   |
```

### set port settings

ntgrrc is able to set various parameters on switch port(s). Only ports whose settings differ from the requested
ones are changed, and the output starts with what changed (see [output formats](#output-formats)).
```--dry-run``` shows what would change without changing the switch.

The GS308E, GS105PE and GS305E support speed, flow control and rate limits. The GS308E and GS105PE have no port
names, so ```--name``` is refused there; the GS305E has them (up to 16 characters), and ntgrrc sends a port's name
with its speed and flow control, as the switch's web UI does, so changing those keeps the name. These switches
apply speed and flow control changes in the background, so ```port set``` waits a few seconds for each port. Their
port status reads ```Up```/```Down```. They have no PoE ports, so the ```poe``` commands don't apply to them.

#### Port Name

To change the port name (within the switch's limit of 1-16 characters), pass the name using `-n` and the desired name in quotes. More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc port set -p 1 -n 'port #1' --address gs305ep```

```markdown
Changed:
- port 1: name '' -> port #1

| Port ID | Port Name | Speed | Ingress Limit | Egress Limit | Flow Control |
|---------|-----------|-------|---------------|--------------|--------------|
| 1       | port #1   | Auto  | No Limit      | No Limit     | Off          |

```

To clear the set name, supply an empty, but quoted string. More than one port number can be provided.

```ntgrrc port set -p 1 -n '' --address gs305ep```

```markdown
Changed:
- port 1: name port #1 -> ''

| Port ID | Port Name | Speed | Ingress Limit | Egress Limit | Flow Control |
|---------|-----------|-------|---------------|--------------|--------------|
| 1       |           | Auto  | No Limit      | No Limit     | Off          |
```

#### Speed

To change the port speed, use `-s` and the desired speed ('100M full', '100M half', '10M full', '10M half', 'Auto', 'Disable') in quotes. More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc port set -p 1 -s '100M half' --address gs305ep```

```markdown
Changed:
- port 1: speed Auto -> 100M half

| Port ID | Port Name | Speed     | Ingress Limit | Egress Limit | Flow Control |
|---------|-----------|-----------|---------------|--------------|--------------|
| 1       |           | 100M half | No Limit      | No Limit     | Off          |
```

#### In Rate Limit

To change the in rate limit, use `-i` and the desired rate limit ('1 Mbit/s', '128 Mbit/s', '16 Mbit/s', '2 Mbit/s', '256 Mbit/s', '32 Mbit/s', '4 Mbit/s', '512 Kbit/s', '512 Mbit/s', '64 Mbit/s', '8 Mbit/s', 'No Limit') in quotes. More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc port set -p 1 -i '16 Mbit/s' --address gs305ep```

```markdown
Changed:
- port 1: ingress limit No Limit -> 16 Mbit/s

| Port ID | Port Name | Speed | Ingress Limit | Egress Limit | Flow Control |
|---------|-----------|-------|---------------|--------------|--------------|
| 1       |           | Auto  | 16 Mbit/s     | No Limit     | Off          |
```

#### Out Rate Limit

To change the out rate limit, use `-o` and the desired rate limit ('1 Mbit/s', '128 Mbit/s', '16 Mbit/s', '2 Mbit/s', '256 Mbit/s', '32 Mbit/s', '4 Mbit/s', '512 Kbit/s', '512 Mbit/s', '64 Mbit/s', '8 Mbit/s', 'No Limit') in quotes. More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc port set -p 1 -o '16 Mbit/s' --address gs305ep```

```markdown
Changed:
- port 1: egress limit No Limit -> 16 Mbit/s

| Port ID | Port Name | Speed | Ingress Limit | Egress Limit | Flow Control |
|---------|-----------|-------|---------------|--------------|--------------|
| 1       |           | Auto  | 16 Mbit/s     | 16 Mbit/s    | Off          |
```

#### Flow Control

To change the flow control setting for a port, use `--flow-control` and the desired setting ('On', 'Off') in quotes. More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc port set -p 1 --flow-control 'On' --address gs305epp```

```markdown
Changed:
- port 1: flow control Off -> On

| Port ID | Port Name | Speed | Ingress Limit | Egress Limit | Flow Control |
|---------|-----------|-------|---------------|--------------|--------------|
| 1       |           | Auto  | 16 Mbit/s     | 16 Mbit/s    | On           |
```

### show Power Over Ethernet (POE)

Once a session is created, you can fetch POE settings and status.

#### Settings

The switch's PoE settings are printed in Markdown table format.
This means, separated by | (pipe) and optional suffixes with blanks.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe settings --address gs316ep```

```markdown
| Port ID | Port Name        | Port Power | Mode        | Priority | Limit Type | Limit (W) | Type                 | Longer Detection Time |
|---------|------------------|------------|-------------|----------|------------|-----------|----------------------|-----------------------|
| 1       | AGER 31 SUR Tech | enabled    | Legacy      | High     | User       | 30.0      | IEEE802              | Disable               |
| 2       | foobar           | enabled    | 802.3at     | Low      | User       | 30.0      | IEEE802              | Disable               |
| 3       | zzz              | enabled    | 802.3at     | Low      | User       | 30.0      | 4pt 802.3af + Legacy | Disable               |
| 4       | uuu              | enabled    | 802.3at     | Low      | User       | 30.0      | IEEE802              | Disable               |
```

#### Status

The switch's POE status are printed in Markdown table format.
This means, separated by | (pipe) and optional suffixes with blanks.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe status --address gs305ep```

```markdown
| Port ID | Port Name | Status           | PortPwr class | Voltage (V) | Current (mA) | PortPwr (W) | Temp. (°C) | Error status |
|---------|-----------|------------------|---------------|-------------|--------------|-------------|------------|--------------|
| 1       | Camera    | Delivering Power | 0             | 53          | 82           | 4.40        | 30         | No Error     |
| 2       |           | Searching        |               | 0           | 0            | 0.00        | 30         | No Error     |
| 3       |           | Searching        |               | 0           | 0            | 0.00        | 30         | No Error     |
| 4       |           | Searching        |               | 0           | 0            | 0.00        | 30         | No Error     |
```

### set Power Over Ethernet (POE)

ntgrrc is able to set various parameters on PoE port(s). Only ports whose settings differ from the requested
ones are changed, and the output starts with what changed (see [output formats](#output-formats)).
```--dry-run``` shows what would change without changing the switch.

#### Port Power

To enable or disable port power, pass the port number using `-p` and `--power enable` to enable power or `--power disable` to disable power. More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe set -p 3 -p 4 --power enable --address gs305ep```

```markdown
Changed:
- port 3: power disabled -> enabled
- port 4: power disabled -> enabled

| Port ID | Port Name | Port Power | Mode        | Priority | Limit Type | Limit (W) | Type    | Longer Detection Time |
|---------|-----------|------------|-------------|----------|------------|-----------|---------|-----------------------|
| 3       |           | enabled    | Legacy      | High     | User       | 30.0      | IEEE802 | Disable               |
| 4       |           | enabled    | 802.3at     | Low      | User       | 30.0      | IEEE802 | Disable               |

```

#### Port Power Mode

To change the port power mode, pass the port number using `-p` and `--mode` with the desired power mode (802.3af, legacy, pre-802.3at, 802.3at). More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe set -p 3 -p 4 --mode legacy --address gs305ep```

```markdown
Changed:
- port 4: mode 802.3at -> legacy

| Port ID | Port Name | Port Power | Mode        | Priority | Limit Type | Limit (W) | Type    | Longer Detection Time |
|---------|-----------|------------|-------------|----------|------------|-----------|---------|-----------------------|
| 3       |           | enabled    | Legacy      | High     | User       | 30.0      | IEEE802 | Disable               |
| 4       |           | enabled    | Legacy      | Low      | User       | 30.0      | IEEE802 | Disable               |
```

#### Port Priority

To change port priority, pass the port number using `-p` and `--priority` with the desired priority (low, high, critical). More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe set -p 3 -p 5 --priority critical --address gs305ep```

```markdown
Changed:
- port 3: priority High -> critical
- port 5: priority Low -> critical

| Port ID | Port Name | Port Power | Mode        | Priority | Limit Type | Limit (W) | Type    | Longer Detection Time |
|---------|-----------|------------|-------------|----------|------------|-----------|---------|-----------------------|
| 3       |           | enabled    | Legacy      | critical | User       | 30.0      | IEEE802 | Disable               |
| 5       |           | enabled    | Legacy      | critical | User       | 30.0      | IEEE802 | Disable               |
```

#### Power Limit

To change the power limit for a port, pass the port number using `-p` and `--pwr-limit` with the desired limit. More than one port number can be provided. 
Like their web page, the GS30x switches accept 3.0 to 30.0 W (3.0 to 15.4 W in 802.3af mode). Their default of 31.2 W
is kept until you change a port's limit.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe set -p 3 -p 5 --pwr-limit 5 --address gs305ep```

```markdown
Changed:
- port 3: limit (W) 30.0 -> 5.0
- port 5: limit (W) 30.0 -> 5.0

| Port ID | Port Name | Port Power | Mode        | Priority | Limit Type | Limit (W) | Type    | Longer Detection Time |
|---------|-----------|------------|-------------|----------|------------|-----------|---------|-----------------------|
| 3       |           | enabled    | Legacy      | critical | User       | 5.0       | IEEE802 | Disable               |
| 5       |           | enabled    | Legacy      | critical | User       | 5.0       | IEEE802 | Disable               |
```

#### Power Limit Type

To change the power limit type for a port, pass the port number using `-p` and `--limit-type` with the desired limit type (none, class, user). More than one port number can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe set -p 3 -p 5 --limit-type class --address gs305ep```

```markdown
Changed:
- port 3: limit type User -> class
- port 5: limit type User -> class

| Port ID | Port Name | Port Power | Mode        | Priority | Limit Type | Limit (W) | Type    | Longer Detection Time |
|---------|-----------|------------|-------------|----------|------------|-----------|---------|-----------------------|
| 3       |           | enabled    | Legacy      | critical | class      | 30.0      | IEEE802 | Disable               |
| 5       |           | enabled    | Legacy      | critical | class      | 30.0      | IEEE802 | Disable               |
```

#### Detection type

To change the detection type for a port, pass the port number using `-p` and `--detect-type` with the desired detection type. More than one port can be provided.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe set -p 3 -p 5 --detect-type "4pt 802.3af + Legacy" -a gs305ep```

```markdown
Changed:
- port 3: detection type IEEE802 -> 4pt 802.3af + Legacy
- port 5: detection type IEEE802 -> 4pt 802.3af + Legacy

| Port ID | Port Name | Port Power | Mode        | Priority | Limit Type | Limit (W) | Type                 | Longer Detection Time |
|---------|-----------|------------|-------------|----------|------------|-----------|----------------------|-----------------------|
| 3       |           | enabled    | Legacy      | critical | User       | 30.0      | 4pt 802.3af + Legacy | Disable               |
| 5       |           | enabled    | Legacy      | critical | User       | 30.0      | 4pt 802.3af + Legacy | Disable               |
```

#### cycle Power Over Ethernet (POE)

ntgrrc is able to power cycle one or more PoE ports.

Use the ```--output-format=json``` flag, to get JSON output instead.

```ntgrrc poe cycle -p 3 -p 5 --address gs305ep```
Alternativly, you can achieve the same request with this
```ntgrrc poe cycle --address gs305ep --port=3,5```

```markdown
| Port ID | Port Name        | Status           | PortPwr class | Voltage (V) | Current (mA) | PortPwr (W) | Temp. (°C) | Error status |
|---------|------------------|------------------|---------------|-------------|--------------|-------------|------------|--------------|
| 3       | Camera           | Delivering Power |               | 54          | 24           | 1.30        | 30         | No Error     |
| 5       | Sensor           | Searching        |               | 0           | 0            | 0.00        | 30         | Power Denied |
```
