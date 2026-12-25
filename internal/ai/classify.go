// Package ai lets an AI model investigate and change a server over the tab's SSH
// connection: it proposes commands and file edits as tool calls, read-only ones
// run at once, and everything else waits for the user's approval.
package ai

import (
	"path"
	"regexp"
	"strings"
)

// Verdict says whether a command may run without asking.
type Verdict struct {
	ReadOnly bool   `json:"readOnly"`
	Danger   string `json:"danger"` // non-empty: why the command is dangerous
	Why      string `json:"why"`    // why it needs approval
}

// Dangerous commands, matched against each simple command (program + arguments)
// after sudo/timeout/env prefixes are removed.
var dangerous = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`^rm\s+(.*\s)?(-\S*[rR]\S*f|-\S*f\S*[rR]|--recursive|-[rR]\b)`), "deletes files and folders recursively (rm -r)"},
	{regexp.MustCompile(`^(mkfs(\.\w+)?|wipefs|fdisk|parted|sgdisk|mkswap|pvremove|vgremove|lvremove)\b`), "changes disks or partitions"},
	{regexp.MustCompile(`^dd\b.*\bof=`), "writes raw data with dd"},
	{regexp.MustCompile(`^(shutdown|reboot|poweroff|halt)\b|^init\s+[06]\b|^systemctl\s+(\S+\s+)*(reboot|poweroff|halt|kexec|rescue|emergency)\b`), "shuts down or restarts the server"},
	{regexp.MustCompile(`^(iptables|ip6tables)\s+(\S+\s+)*(-F|--flush|-X|-P)\b|^nft\s+flush\b|^ufw\s+(disable|reset)\b|^systemctl\s+(stop|disable)\s+(.*\s)?(firewalld|ufw|nftables|iptables)\b`), "changes or clears the firewall"},
	{regexp.MustCompile(`^(systemctl\s+(stop|restart|disable)\s+(.*\s)?(sshd?|ssh\.service|sshd\.service|NetworkManager|networking|systemd-networkd)\b)|^(ip\s+link\s+set\s+\S+\s+down|ifdown)\b`), "can cut off your SSH connection"},
	{regexp.MustCompile(`^chmod\s+(-\S+\s+)*-R\s+0?777\b|^(chmod|chown)\s+(-\S+\s+)*-R\s+\S+\s+/(\s|$)`), "changes permissions or owners recursively"},
	{regexp.MustCompile(`^(userdel|deluser|passwd|chpasswd|usermod)\b|^crontab\s+-r\b`), "changes user accounts or removes a crontab"},
	{regexp.MustCompile(`^(kill|pkill|killall)\s+(.*\s)?(-9|-KILL|-SIGKILL)?\s*(1|-1)$`), "kills every process"},
}

// rawDanger is checked on the whole command line.
var rawDanger = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`:\(\)\s*\{`), "fork bomb"},
	{regexp.MustCompile(`>\s*/dev/(sd|nvme|vd|hd|xvd|mmcblk)`), "writes straight to a disk"},
	{regexp.MustCompile(`\brm\s+(-\S+\s+)*(/|/\*|~|/(etc|usr|var|boot|bin|lib|home|root))(\s|$)`), "deletes a system folder"},
}

// Danger returns why cmd is dangerous, or "".
func Danger(cmd string) string {
	for _, d := range rawDanger {
		if d.re.MatchString(cmd) {
			return d.why
		}
	}
	segs, why := split(cmd)
	if why != "" {
		return ""
	}
	for _, w := range segs {
		if d := segmentDanger(w); d != "" {
			return d
		}
	}
	return ""
}

func segmentDanger(w []string) string {
	w = unwrap(w)
	if len(w) == 0 {
		return ""
	}
	prog := path.Base(w[0])
	// sh -c '...' / bash -c '...': look inside.
	if (prog == "sh" || prog == "bash" || prog == "zsh") && len(w) >= 3 && w[1] == "-c" {
		return Danger(w[2])
	}
	line := strings.Join(append([]string{prog}, w[1:]...), " ")
	for _, d := range dangerous {
		if d.re.MatchString(line) {
			return d.why
		}
	}
	return ""
}

// unwrap removes sudo/doas, timeout N, nohup, nice, env and VAR=value prefixes.
func unwrap(w []string) []string {
	for len(w) > 0 {
		p := path.Base(w[0])
		switch {
		case strings.Contains(w[0], "=") && !strings.HasPrefix(w[0], "-") && !strings.HasPrefix(w[0], "="):
			w = w[1:]
		case p == "sudo" || p == "doas" || p == "nohup" || p == "env" || p == "nice" || p == "ionice" || p == "stdbuf":
			w = w[1:]
			for len(w) > 0 && strings.HasPrefix(w[0], "-") {
				opt := w[0]
				w = w[1:]
				if (p == "sudo" && (opt == "-u" || opt == "-g")) || (p == "nice" && opt == "-n") {
					if len(w) > 0 {
						w = w[1:]
					}
				}
			}
		case p == "timeout":
			w = w[1:]
			for len(w) > 0 && strings.HasPrefix(w[0], "-") {
				w = w[1:]
			}
			if len(w) > 0 {
				w = w[1:] // duration
			}
		default:
			return w
		}
	}
	return w
}

// Classify decides whether cmd only reads. It is conservative: anything it does
// not understand needs approval.
func Classify(cmd string) Verdict {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return Verdict{Why: "empty command"}
	}
	if d := Danger(cmd); d != "" {
		return Verdict{Danger: d, Why: d}
	}
	if strings.Contains(cmd, "$(") || strings.Contains(cmd, "`") || strings.Contains(cmd, "<(") || strings.Contains(cmd, ">(") {
		return Verdict{Why: "runs a command inside the command"}
	}
	segs, why := split(cmd)
	if why != "" {
		return Verdict{Why: why}
	}
	for _, words := range segs {
		if why := readOnlySegment(words); why != "" {
			return Verdict{Why: why}
		}
	}
	return Verdict{ReadOnly: true}
}

// split breaks a command line into simple commands (on | || && ; and newlines),
// honouring quotes. Output redirections other than to /dev/null, and running in
// the background, make it non-read-only.
func split(s string) ([][]string, string) {
	var (
		segs  [][]string
		words []string
		cur   strings.Builder
		inW   bool
	)
	endWord := func() {
		if inW {
			words = append(words, cur.String())
			cur.Reset()
			inW = false
		}
	}
	endSeg := func() {
		endWord()
		if len(words) > 0 {
			segs = append(segs, words)
		}
		words = nil
	}
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '\'':
			inW = true
			j := i + 1
			for j < len(r) && r[j] != '\'' {
				cur.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return nil, "unbalanced quote"
			}
			i = j
		case c == '"':
			inW = true
			j := i + 1
			for j < len(r) && r[j] != '"' {
				if r[j] == '\\' && j+1 < len(r) {
					j++
				}
				cur.WriteRune(r[j])
				j++
			}
			if j >= len(r) {
				return nil, "unbalanced quote"
			}
			i = j
		case c == '\\' && i+1 < len(r):
			inW = true
			i++
			cur.WriteRune(r[i])
		case c == ' ' || c == '\t':
			endWord()
		case c == '\n' || c == ';' || c == '|':
			endSeg()
			if c == '|' && i+1 < len(r) && r[i+1] == '|' {
				i++
			}
		case c == '&':
			if i+1 < len(r) && r[i+1] == '&' {
				endSeg()
				i++
				continue
			}
			if i+1 < len(r) && r[i+1] == '>' { // &>file
				endWord()
				t, n := redirTarget(r, i+2)
				if t != "/dev/null" {
					return nil, "writes output to a file"
				}
				i = n - 1
				continue
			}
			if inW && strings.HasSuffix(cur.String(), ">") { // 2>&1 handled below; stray >&
				return nil, "redirects output"
			}
			return nil, "runs in the background (&)"
		case c == '>':
			// Drop an fd number already collected into the current word (e.g. the "2" of 2>).
			if inW && strings.Trim(cur.String(), "0123456789") == "" {
				cur.Reset()
				inW = false
			}
			endWord()
			j := i + 1
			if j < len(r) && r[j] == '>' {
				j++
			}
			if j < len(r) && r[j] == '&' { // 2>&1, >&2
				k := j + 1
				for k < len(r) && r[k] >= '0' && r[k] <= '9' {
					k++
				}
				if k == j+1 {
					return nil, "redirects output"
				}
				i = k - 1
				continue
			}
			t, n := redirTarget(r, j)
			if t != "/dev/null" {
				return nil, "writes output to a file"
			}
			i = n - 1
		case c == '<':
			endWord()
			if i+1 < len(r) && r[i+1] == '<' {
				return nil, "uses a here-document"
			}
			_, n := redirTarget(r, i+1) // reading a file is fine
			i = n - 1
		default:
			inW = true
			cur.WriteRune(c)
		}
	}
	endSeg()
	if len(segs) == 0 {
		return nil, "empty command"
	}
	return segs, ""
}

// redirTarget reads the word after a redirection operator.
func redirTarget(r []rune, i int) (string, int) {
	for i < len(r) && (r[i] == ' ' || r[i] == '\t') {
		i++
	}
	var b strings.Builder
	for i < len(r) && !strings.ContainsRune(" \t\n;|&<>", r[i]) {
		if r[i] != '"' && r[i] != '\'' {
			b.WriteRune(r[i])
		}
		i++
	}
	return b.String(), i
}

// Programs that only read, whatever their arguments.
var plainRead = setOf(`ls ll cat head tail grep egrep fgrep zgrep zcat bzcat xzcat wc sort uniq cut tr column nl
	file stat readlink realpath basename dirname pwd whoami id groups uname uptime cal df du free vmstat iostat
	mpstat lscpu lsblk lsof lsmod lspci lsusb blkid findmnt ps pgrep pstree ss netstat traceroute tracepath
	dig nslookup host whois getent which whereis type env printenv echo printf test true false last lastlog
	w who users getenforce sestatus iptables-save ip6tables-save apt-cache md5sum sha1sum sha256sum
	diff cmp strings hexdump od jq yq namei tree cd nproc arch ldd`)

func setOf(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// readOnlySegment returns "" when one simple command only reads.
func readOnlySegment(w []string) string {
	// Leading VAR=value assignments (e.g. SYSTEMD_PAGER=cat) only affect this command.
	for len(w) > 0 && strings.Contains(w[0], "=") && !strings.HasPrefix(w[0], "-") && !strings.HasPrefix(w[0], "=") {
		w = w[1:]
	}
	if len(w) == 0 {
		return ""
	}
	prog := path.Base(w[0])
	args := w[1:]
	if prog == "timeout" && len(args) >= 2 { // timeout 5 cmd ...
		i := 0
		for i < len(args) && strings.HasPrefix(args[i], "-") {
			i++
		}
		if i+1 < len(args) {
			return readOnlySegment(args[i+1:])
		}
	}
	if prog == "sudo" || prog == "su" || prog == "doas" {
		return "runs as another user (sudo)"
	}
	if plainRead[prog] {
		return ""
	}
	if f, ok := conditional[prog]; ok {
		if f(args) {
			return ""
		}
		return prog + " with these options can change the server"
	}
	return "\"" + prog + "\" is not on the read-only list"
}

// sub returns the first argument that is not an option.
func sub(args []string) string {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}

func subIn(set string) func([]string) bool {
	m := setOf(set)
	return func(a []string) bool { return m[sub(a)] }
}

func noneOf(bad string) func([]string) bool {
	m := setOf(bad)
	return func(a []string) bool {
		for _, x := range a {
			k, _, _ := strings.Cut(x, "=")
			if m[k] {
				return false
			}
		}
		return true
	}
}

func onlyFlags(ok string) func([]string) bool {
	m := setOf(ok)
	return func(a []string) bool {
		if len(a) == 0 {
			return false
		}
		for _, x := range a {
			if !m[x] {
				return false
			}
		}
		return true
	}
}

func hasAny(a []string, set string) bool {
	m := setOf(set)
	for _, x := range a {
		if m[x] {
			return true
		}
	}
	return false
}

var conditional = map[string]func([]string) bool{
	"find": noneOf("-delete -exec -execdir -ok -okdir -fprint -fprint0 -fprintf -fls"),
	"systemctl": subIn(`status is-active is-enabled is-failed list-units list-unit-files list-timers list-sockets
		list-dependencies cat show show-environment get-default --version`),
	"service":    func(a []string) bool { return len(a) == 2 && a[1] == "status" || len(a) == 1 && a[0] == "--status-all" },
	"journalctl": noneOf("--vacuum-size --vacuum-time --vacuum-files --rotate --flush --relinquish-var --sync --setup-keys --update-catalog"),
	"ip": func(a []string) bool {
		s := sub(a)
		if !setOf("a addr address r route l link n neigh neighbour rule maddr -br")[s] && s != "" {
			return false
		}
		rest := a[indexOf(a, s)+1:]
		return len(rest) == 0 || setOf("show list ls get")[rest[0]] || strings.HasPrefix(rest[0], "-")
	},
	"ifconfig": func(a []string) bool { return len(a) <= 1 || len(a) == 2 && a[0] == "-a" },
	"route":    func(a []string) bool { return len(a) == 0 || onlyFlags("-n -e -ee -v")(a) },
	"arp":      func(a []string) bool { return len(a) == 0 || onlyFlags("-a -n -an -na -v")(a) },
	"ping":     func(a []string) bool { return hasAny(a, "-c") || anyPrefix(a, "-c") },
	"top":      func(a []string) bool { return hasAny(a, "-b -bn1 -bn 1") || anyPrefix(a, "-b") },
	"date":     noneOf("-s --set"),
	"hostname": func(a []string) bool {
		return len(a) == 0 || onlyFlags("-f -I -i -A -s -d --fqdn --all-ip-addresses")(a)
	},
	"hostnamectl": func(a []string) bool { return len(a) == 0 || sub(a) == "status" },
	"timedatectl": func(a []string) bool {
		return len(a) == 0 || setOf("status show list-timezones timesync-status")[sub(a)]
	},
	"localectl": func(a []string) bool { return len(a) == 0 || setOf("status list-locales list-keymaps")[sub(a)] },
	"loginctl": func(a []string) bool {
		return len(a) == 0 || strings.HasPrefix(sub(a), "list-") || strings.HasPrefix(sub(a), "show")
	},
	"sysctl": func(a []string) bool { return !hasAny(a, "-w --write -p --load --system") && !anyContains(a, "=") },
	"ulimit": func(a []string) bool { return len(a) == 1 && a[0] == "-a" },
	"crontab": func(a []string) bool {
		return onlyFlags("-l")(a) || len(a) == 3 && a[0] == "-l" && a[1] == "-u" || len(a) == 3 && a[0] == "-u" && a[2] == "-l"
	},
	"ufw": func(a []string) bool { return sub(a) == "status" || sub(a) == "show" },
	"firewall-cmd": func(a []string) bool {
		for _, x := range a {
			if !(strings.HasPrefix(x, "--list") || strings.HasPrefix(x, "--get") || strings.HasPrefix(x, "--query") || x == "--state" || strings.HasPrefix(x, "--zone")) {
				return false
			}
		}
		return len(a) > 0
	},
	"iptables":  iptablesRead,
	"ip6tables": iptablesRead,
	"nft":       func(a []string) bool { return sub(a) == "list" },
	"docker":    containerRead,
	"podman":    containerRead,
	"kubectl":   subIn("get describe logs top version explain api-resources api-versions cluster-info"),
	"git":       subIn("status log diff show remote rev-parse describe branch tag ls-files blame shortlog --version"),
	"nginx":     onlyFlags("-t -T -v -V -q"),
	"apachectl": func(a []string) bool {
		return onlyFlags("-t -S -M -v -V -t -D DUMP_VHOSTS DUMP_MODULES")(a) || sub(a) == "configtest" || sub(a) == "status"
	},
	"apache2ctl": func(a []string) bool {
		return onlyFlags("-t -S -M -v -V")(a) || sub(a) == "configtest" || sub(a) == "status"
	},
	"httpd":           onlyFlags("-t -S -M -v -V"),
	"sshd":            onlyFlags("-t -T"),
	"named-checkconf": func([]string) bool { return true },
	"named-checkzone": func([]string) bool { return true },
	"php":             onlyFlags("-v -m -i --version --ini"),
	"python3":         onlyFlags("--version -V"),
	"python":          onlyFlags("--version -V"),
	"node":            onlyFlags("-v --version"),
	"java":            onlyFlags("-version --version"),
	"dpkg":            onlyFlagsWithArgs("-l --list -L --listfiles -s --status -S --search -p --print-avail --get-selections --print-architecture -V --verify"),
	"dpkg-query":      func([]string) bool { return true },
	"apt":             subIn("list show policy search depends rdepends madison"),
	"rpm":             func(a []string) bool { return len(a) > 0 && strings.HasPrefix(a[0], "-q") || hasAny(a, "-V --verify") },
	"dnf":             subIn("list info search repolist provides history repoquery check-update"),
	"yum":             subIn("list info search repolist provides history check-update"),
	"snap":            subIn("list info version services"),
	"pip":             subIn("list show freeze --version"),
	"pip3":            subIn("list show freeze --version"),
	"npm":             subIn("ls list view --version -v"),
	"openssl":         subIn("x509 version s_client verify ciphers"),
	"curl":            curlRead,
	"awk":             func(a []string) bool { return false },
	"sed":             func(a []string) bool { return false },
	"mount":           func(a []string) bool { return len(a) == 0 || onlyFlags("-l")(a) },
	"swapon":          onlyFlags("--show -s --summary"),
	"lvs":             func([]string) bool { return true },
	"vgs":             func([]string) bool { return true },
	"pvs":             func([]string) bool { return true },
	"mysql":           func([]string) bool { return false },
	"command":         func(a []string) bool { return len(a) == 2 && a[0] == "-v" },
}

func indexOf(a []string, s string) int {
	for i, x := range a {
		if x == s {
			return i
		}
	}
	return -1
}

func anyPrefix(a []string, p string) bool {
	for _, x := range a {
		if strings.HasPrefix(x, p) {
			return true
		}
	}
	return false
}

func anyContains(a []string, s string) bool {
	for _, x := range a {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

// onlyFlagsWithArgs: the first argument must be one of the listed flags; the rest are names.
func onlyFlagsWithArgs(ok string) func([]string) bool {
	m := setOf(ok)
	return func(a []string) bool { return len(a) > 0 && m[a[0]] }
}

func iptablesRead(a []string) bool {
	if hasAny(a, "-A --append -D --delete -I --insert -R --replace -F --flush -X --delete-chain -P --policy -N --new-chain -Z --zero -E --rename-chain") {
		return false
	}
	return hasAny(a, "-L --list -S --list-rules") || anyPrefix(a, "-nL") || anyPrefix(a, "-L")
}

func containerRead(a []string) bool {
	s := sub(a)
	switch s {
	case "ps", "logs", "inspect", "images", "version", "info", "top", "port", "history", "diff":
		return true
	case "stats":
		return hasAny(a, "--no-stream")
	case "network", "volume", "image", "container", "compose", "system":
		rest := a[indexOf(a, s)+1:]
		r := sub(rest)
		return setOf("ls list inspect ps logs config df images")[r]
	}
	return false
}

// curlRead allows fetching a page or its headers to the screen; sending data,
// uploading or saving to a file needs approval.
func curlRead(a []string) bool {
	if len(a) == 0 {
		return false
	}
	okShort := "sSILkvfiLm"
	okLong := setOf("--silent --show-error --head --include --location --insecure --verbose --fail --max-time --connect-timeout --compressed --http1.1 --http2 -m")
	for i := 0; i < len(a); i++ {
		x := a[i]
		switch {
		case x == "-m" || x == "--max-time" || x == "--connect-timeout":
			i++ // value
		case strings.HasPrefix(x, "--"):
			k, _, _ := strings.Cut(x, "=")
			if !okLong[k] {
				return false
			}
		case strings.HasPrefix(x, "-"):
			for _, c := range x[1:] {
				if !strings.ContainsRune(okShort, c) {
					return false
				}
			}
		}
	}
	return true
}
