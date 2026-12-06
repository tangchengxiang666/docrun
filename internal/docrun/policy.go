package docrun

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// PolicyOptions controls which commands docrun is willing to run.
// The checker is a heuristic, not a security boundary.
type PolicyOptions struct {
	// Network is true when the fenced block opted into network examples.
	Network bool
	// AllowHosts is the --allow-network list. "*" allows every host.
	AllowHosts []string
}

// Decision is the safety checker's answer for one command string.
type Decision struct {
	Allow  bool
	Reason string
}

// CheckCommand reports whether command may be executed.
// A command that cannot be analyzed is refused.
func CheckCommand(command string, opt PolicyOptions) Decision {
	if strings.TrimSpace(command) == "" {
		return Decision{Allow: true}
	}
	if forkBombRE.MatchString(command) {
		return refuse("fork bomb")
	}
	if err := refuseBrace(command); err != nil {
		return refuse(err.Error())
	}
	cmds, err := parseSimpleCommands(command)
	if err != nil {
		return refuse("cannot analyze command safely: " + err.Error())
	}
	for _, cmd := range cmds {
		if d := checkOne(cmd, opt); !d.Allow {
			return d
		}
	}
	return Decision{Allow: true}
}

func refuse(reason string) Decision {
	return Decision{Allow: false, Reason: "blocked: " + reason}
}

var forkBombRE = regexp.MustCompile(`:\(\)\s*\{`)

func refuseBrace(command string) error {
	p := &cmdParser{s: command}
	for !p.eof() {
		switch p.peek() {
		case '\\':
			p.i++
			if !p.eof() {
				p.i++
			}
		case '\'':
			p.i++
			for !p.eof() && p.peek() != '\'' {
				p.i++
			}
			if !p.eof() {
				p.i++
			}
		case '"':
			p.i++
			for !p.eof() && p.peek() != '"' {
				if p.peek() == '\\' {
					p.i++
				}
				if !p.eof() {
					p.i++
				}
			}
			if !p.eof() {
				p.i++
			}
		case '{':
			start := p.i
			p.i++
			for !p.eof() && p.peek() != '}' && p.peek() != '\n' && p.peek() != '"' && p.peek() != '\'' {
				p.i++
			}
			if !p.eof() && p.peek() == '}' {
				body := command[start+1 : p.i]
				if strings.Contains(body, ",") && !strings.ContainsAny(body, " \t") {
					return fmt.Errorf("brace expansion cannot be analyzed safely")
				}
				p.i++
			}
		default:
			p.i++
		}
	}
	return nil
}

func checkOne(cmd simpleCmd, opt PolicyOptions) Decision {
	for _, target := range cmd.Redirs {
		if badRedirect(target) {
			return refuse(fmt.Sprintf("redirect to %q", target))
		}
	}
	bin, args := commandBin(cmd.Argv)
	if bin == "" {
		return Decision{Allow: true}
	}
	if isShellBin(bin) {
		if script, ok := shellCArg(args); ok {
			return CheckCommand(script, opt)
		}
		// `curl | sh` feeds a script on stdin. Refuse shells whose script we
		// cannot see. `bash script.sh` still has a file argument and is allowed.
		if len(positional(args)) == 0 {
			return refuse(bin + " with no script file is not run from docs")
		}
	}
	if bin == "eval" {
		return CheckCommand(strings.Join(args, " "), opt)
	}
	if bin == "exec" {
		return checkOne(simpleCmd{Argv: args, Redirs: cmd.Redirs}, opt)
	}
	if bin == "busybox" && len(args) > 0 {
		return checkOne(simpleCmd{Argv: args, Redirs: cmd.Redirs}, opt)
	}
	if reason := dangerousBin(bin, args); reason != "" {
		return refuse(reason)
	}
	if inlineInterpreter(bin, args) {
		return refuse(fmt.Sprintf("inline %s code is not run from docs", bin))
	}
	if isNetworkCommand(bin, args) {
		return checkNetwork(bin, args, opt)
	}
	return Decision{Allow: true}
}

func commandBin(argv []string) (string, []string) {
	i := 0
	for i < len(argv) {
		if argv[i] == "" {
			i++
			continue
		}
		if isAssignment(argv[i]) {
			i++
			continue
		}
		base := filepath.Base(argv[i])
		switch base {
		case "env":
			i++
			for i < len(argv) {
				if argv[i] == "-u" && i+1 < len(argv) {
					i += 2
					continue
				}
				if strings.HasPrefix(argv[i], "-") || isAssignment(argv[i]) {
					i++
					continue
				}
				break
			}
			continue
		case "command", "builtin", "time", "nohup", "nice":
			i++
			for i < len(argv) && strings.HasPrefix(argv[i], "-") {
				if (argv[i] == "-n" || argv[i] == "--adjustment") && i+1 < len(argv) {
					i += 2
					continue
				}
				i++
			}
			continue
		default:
			return base, argv[i+1:]
		}
	}
	return "", nil
}

func isAssignment(s string) bool {
	i := strings.IndexByte(s, '=')
	if i <= 0 {
		return false
	}
	for _, r := range s[:i] {
		if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func isShellBin(bin string) bool {
	switch bin {
	case "sh", "bash", "dash", "ash", "zsh", "ksh", "mksh":
		return true
	default:
		return false
	}
}

func shellCArg(args []string) (string, bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if a == "-c" && i+1 < len(args) {
			return args[i+1], true
		}
		// Combined short flags, for example bash -lc 'echo hi'.
		if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.HasSuffix(a, "c") && len(a) > 2 && i+1 < len(args) {
			return args[i+1], true
		}
	}
	return "", false
}

func positional(args []string) []string {
	var out []string
	for _, a := range args {
		if a == "--" {
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		out = append(out, a)
	}
	return out
}

func dangerousBin(bin string, args []string) string {
	switch bin {
	case "sudo", "su", "doas", "pkexec":
		return bin + " is not run from docs"
	case "shutdown", "reboot", "poweroff", "halt", "telinit":
		return bin + " is not run from docs"
	case "mkfs", "fdisk", "parted", "mkswap", "wipefs":
		return bin + " is not run from docs"
	case "iptables", "ip6tables", "nft", "ufw", "firewall-cmd":
		return bin + " is not run from docs"
	case "useradd", "userdel", "groupadd", "groupdel", "passwd", "chpasswd", "visudo":
		return bin + " is not run from docs"
	case "mount", "umount", "modprobe", "insmod", "rmmod", "sysctl":
		return bin + " is not run from docs"
	case "dd":
		return "dd is not run from docs"
	}
	if strings.HasPrefix(bin, "mkfs.") {
		return bin + " is not run from docs"
	}
	switch bin {
	case "rm":
		if dangerousRM(args) {
			return "rm of a sensitive or unresolvable path"
		}
	case "chmod", "chown":
		if dangerousChown(args) {
			return bin + " of a sensitive path"
		}
	case "git":
		if firstSub(args) == "push" {
			return "git push is not run from docs"
		}
	case "npm", "pnpm", "yarn", "cargo", "gem", "twine":
		if firstSub(args) == "publish" || (bin == "gem" && firstSub(args) == "push") || (bin == "twine" && firstSub(args) == "upload") {
			return bin + " publish is not run from docs"
		}
	case "docker", "podman":
		if firstSub(args) == "push" {
			return bin + " push is not run from docs"
		}
	}
	return ""
}

func firstSub(args []string) string {
	for _, a := range args {
		if a == "--" {
			return ""
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return a
	}
	return ""
}

func dangerousRM(args []string) bool {
	recursive := false
	var paths []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			paths = append(paths, args[i+1:]...)
			break
		}
		if a == "--recursive" || a == "-r" || a == "-R" {
			recursive = true
			continue
		}
		if strings.HasPrefix(a, "--") {
			continue
		}
		if strings.HasPrefix(a, "-") {
			if strings.ContainsAny(a, "rR") {
				recursive = true
			}
			continue
		}
		paths = append(paths, a)
	}
	if len(paths) == 0 {
		return recursive
	}
	for _, p := range paths {
		if recursive {
			if dangerousRemoveTarget(p) {
				return true
			}
			continue
		}
		if sensitiveDelete(p) {
			return true
		}
	}
	return false
}

func dangerousRemoveTarget(p string) bool {
	if p == "" || p == "-" || p == "." || p == ".." || p == "*" || p == "~" || p == "~/" {
		return true
	}
	if strings.ContainsAny(p, "*?[") || strings.Contains(p, "$") || strings.Contains(p, "`") || strings.HasPrefix(p, "~") {
		return true
	}
	c := path.Clean(p)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") {
		return true
	}
	if sensitiveAbs[c] || strings.HasPrefix(c, "/dev/") {
		return true
	}
	return false
}

func sensitiveDelete(p string) bool {
	if strings.ContainsAny(p, "*?[") || strings.Contains(p, "$") || strings.Contains(p, "`") || strings.HasPrefix(p, "~") {
		return true
	}
	c := path.Clean(p)
	if sensitiveAbs[c] {
		return true
	}
	switch {
	case strings.HasPrefix(c, "/dev/"),
		strings.HasPrefix(c, "/proc/"),
		strings.HasPrefix(c, "/sys/"),
		strings.HasPrefix(c, "/boot/"),
		strings.HasPrefix(c, "/etc/"):
		return true
	}
	return false
}

// sensitiveAbs are directories docrun will not delete, even recursively.
var sensitiveAbs = map[string]bool{
	"/":             true,
	"/bin":          true,
	"/boot":         true,
	"/dev":          true,
	"/etc":          true,
	"/home":         true,
	"/lib":          true,
	"/lib32":        true,
	"/lib64":        true,
	"/libx32":       true,
	"/opt":          true,
	"/proc":         true,
	"/root":         true,
	"/run":          true,
	"/sbin":         true,
	"/sys":          true,
	"/tmp":          true,
	"/usr":          true,
	"/var":          true,
	"/Applications": true,
	"/System":       true,
	"/Windows":      true,
}

// disallowedWorkDirs are exact directories that must not be the working
// directory. Subdirectories such as a project under /home are allowed.
var disallowedWorkDirs = map[string]bool{
	"/":      true,
	"/bin":   true,
	"/boot":  true,
	"/dev":   true,
	"/etc":   true,
	"/lib":   true,
	"/lib64": true,
	"/proc":  true,
	"/root":  true,
	"/sbin":  true,
	"/sys":   true,
	"/usr":   true,
}

func dangerousChown(args []string) bool {
	for _, a := range args {
		if a == "--" {
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		// Modes and owners are not paths. A path contains a slash, is `.`,
		// or is a sensitive name we already know.
		if a == "." || strings.Contains(a, "/") || strings.HasPrefix(a, "~") || sensitiveAbs[path.Clean(a)] {
			if dangerousRemoveTarget(a) || sensitiveDelete(a) || a == "." || a == "/" {
				return true
			}
		}
	}
	return false
}

func badRedirect(target string) bool {
	if target == "" {
		return false
	}
	if strings.ContainsAny(target, "*?[") || strings.Contains(target, "$") || strings.Contains(target, "`") {
		return true
	}
	c := path.Clean(target)
	if strings.HasPrefix(c, "/dev/") {
		base := path.Base(c)
		switch base {
		case "null", "zero", "tty", "random", "urandom", "stdin", "stdout", "stderr", "fd":
			return false
		default:
			return true
		}
	}
	switch {
	case c == "/etc" || strings.HasPrefix(c, "/etc/"),
		c == "/boot" || strings.HasPrefix(c, "/boot/"),
		c == "/proc" || strings.HasPrefix(c, "/proc/"),
		c == "/sys" || strings.HasPrefix(c, "/sys/"),
		c == "/root" || strings.HasPrefix(c, "/root/"):
		return true
	}
	return false
}

func inlineInterpreter(bin string, args []string) bool {
	switch bin {
	case "python", "python2", "python3", "perl", "ruby", "node", "nodejs", "php", "lua", "deno", "bun":
	default:
		return false
	}
	for _, a := range args {
		switch a {
		case "-c", "-e", "-r", "--eval", "-p":
			return true
		}
	}
	return false
}

var networkBins = map[string]bool{
	"curl": true, "wget": true, "aria2c": true,
	"ssh": true, "scp": true, "sftp": true,
	"nc": true, "ncat": true, "netcat": true,
	"ping": true, "ping6": true,
	"dig": true, "nslookup": true, "host": true,
	"ftp": true, "telnet": true, "rsync": true,
	"http": true, "https": true,
}

func isNetworkCommand(bin string, args []string) bool {
	if networkBins[bin] {
		return true
	}
	sub := firstSub(args)
	switch bin {
	case "git":
		switch sub {
		case "clone", "fetch", "pull", "ls-remote", "submodule":
			return true
		}
	case "npm", "pnpm", "yarn", "pip", "pip3":
		switch sub {
		case "install", "add", "update", "i", "ci":
			return true
		}
	case "cargo":
		if sub == "install" {
			return true
		}
	case "go":
		if sub == "get" {
			return true
		}
		if sub == "install" {
			for _, a := range args {
				if a == "install" || strings.HasPrefix(a, "-") {
					continue
				}
				if strings.HasPrefix(a, ".") || strings.HasPrefix(a, "/") {
					continue
				}
				if strings.Contains(a, ".") {
					return true
				}
			}
		}
	case "docker", "podman":
		switch sub {
		case "pull", "login":
			return true
		}
	}
	return false
}

func checkNetwork(bin string, args []string, opt PolicyOptions) Decision {
	hosts := hostsOf(args)
	if !opt.Network {
		if len(hosts) == 1 {
			return refuse(fmt.Sprintf("network command %q talks to %s; add the network attribute and pass --allow-network=%s", bin, hosts[0], hosts[0]))
		}
		if len(hosts) > 1 {
			return refuse(fmt.Sprintf("network command %q is blocked; add the network attribute and pass --allow-network", bin))
		}
		return refuse(fmt.Sprintf("network command %q is blocked; add the network attribute and pass --allow-network", bin))
	}
	if hostAllowed(hosts, opt.AllowHosts) {
		return Decision{Allow: true}
	}
	if len(hosts) == 0 {
		return refuse(fmt.Sprintf("network command %q has no detectable host; pass --allow-network=* to allow it", bin))
	}
	return refuse(fmt.Sprintf("network command %q host %s is not in --allow-network", bin, strings.Join(hosts, ", ")))
}

func hostAllowed(hosts, allow []string) bool {
	star := false
	set := map[string]bool{}
	for _, a := range allow {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "*" {
			star = true
		}
		if a != "" {
			set[a] = true
		}
	}
	if len(hosts) == 0 {
		return star
	}
	if star {
		return true
	}
	for _, h := range hosts {
		if !set[strings.ToLower(h)] {
			return false
		}
	}
	return true
}

func hostsOf(args []string) []string {
	var hosts []string
	seen := map[string]bool{}
	add := func(h string) {
		h = strings.ToLower(strings.TrimSpace(h))
		h = strings.TrimSuffix(h, ".")
		if h == "" || seen[h] {
			return
		}
		seen[h] = true
		hosts = append(hosts, h)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") && !strings.Contains(a, "://") {
			continue
		}
		if h, ok := hostFromArg(a); ok {
			add(h)
			continue
		}
		if looksLikeHost(a) {
			add(a)
		}
	}
	return hosts
}

func hostFromArg(arg string) (string, bool) {
	if strings.Contains(arg, "://") {
		u, err := url.Parse(arg)
		if err == nil && u.Hostname() != "" {
			return u.Hostname(), true
		}
	}
	if strings.HasPrefix(arg, "git@") {
		rest := strings.TrimPrefix(arg, "git@")
		host, _, ok := strings.Cut(rest, ":")
		if ok && host != "" {
			return host, true
		}
	}
	return "", false
}

func looksLikeHost(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") || strings.ContainsAny(s, "/ \t='\"$`") {
		return false
	}
	if s == "localhost" {
		return true
	}
	// example.com, but not flags or bare filenames.
	if strings.Count(s, ".") >= 1 && !strings.HasSuffix(s, ".") {
		return true
	}
	return false
}
