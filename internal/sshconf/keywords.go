package sshconf

import "strings"

// Status says what the application does with a keyword.
type Status string

const (
	Evaluated Status = "evaluated" // understood and used when a host is resolved
	Shown     Status = "shown"     // a valid OpenSSH keyword; resolved by order, value not interpreted
	Unknown   Status = "unknown"   // not an OpenSSH keyword that this version knows
)

var evaluated = set("host match include hostname user port identityfile proxyjump proxycommand ignoreunknown")

// Valid keywords from ssh_config(5) up to OpenSSH 10, plus deprecated ones that OpenSSH accepts.
var known = set(`addkeystoagent addressfamily batchmode bindaddress bindinterface canonicaldomains
	canonicalizefallbacklocal canonicalizehostname canonicalizemaxdots canonicalizepermittedcnames
	casignaturealgorithms certificatefile channeltimeout checkhostip ciphers clearallforwardings compression
	connectionattempts connecttimeout controlmaster controlpath controlpersist dynamicforward
	enableescapecommandline enablesshkeysign escapechar exitonforwardfailure fingerprinthash
	forkafterauthentication forwardagent forwardx11 forwardx11timeout forwardx11trusted gatewayports
	globalknownhostsfile gssapiauthentication gssapiclientidentity gssapidelegatecredentials gssapikeyexchange
	gssapikexalgorithms gssapirenewalforcesrekey gssapiserveridentity gssapitrustdns hashknownhosts
	hostbasedacceptedalgorithms hostbasedauthentication hostkeyalgorithms hostkeyalias identitiesonly
	identityagent ipqos kbdinteractiveauthentication kbdinteractivedevices kexalgorithms knownhostscommand
	localcommand localforward loglevel logverbose macs nohostauthenticationforlocalhost numberofpasswordprompts
	obscurekeystroketiming passwordauthentication permitlocalcommand permitremoteopen pkcs11provider
	preferredauthentications proxyusefdpass pubkeyacceptedalgorithms pubkeyauthentication refuseconnection
	rekeylimit remotecommand remoteforward requesttty requiredrsasize revokedhostkeys securitykeyprovider sendenv
	serveralivecountmax serveraliveinterval sessiontype setenv stdinnull streamlocalbindmask
	streamlocalbindunlink stricthostkeychecking syslogfacility tag tcpkeepalive tunnel tunneldevice
	updatehostkeys userknownhostsfile verifyhostkeydns versionaddendum visualhostkey warnweakcrypto xauthlocation
	afstokenpassing challengeresponseauthentication cipher compressionlevel dsaauthentication fallbacktorsh
	hostbasedkeytypes identityfile2 keepalive kerberosauthentication kerberostgtpassing protocol
	pubkeyacceptedkeytypes rhostsauthentication rhostsrsaauthentication rsaauthentication skeyauthentication
	smartcarddevice tisauthentication useblacklistedkeys usekeychain useprivilegedport useroaming usersh
	globalknownhostsfile2 userknownhostsfile2 connecttimeout`)

// Keywords that collect every value instead of using the first one.
var multi = set("identityfile certificatefile localforward remoteforward dynamicforward sendenv")

// Keywords whose value is the rest of the line and may run a program or contain a secret. They are
// never executed, and reports never contain their values.
var commands = set("proxycommand localcommand remotecommand knownhostscommand")

// setenv can hold secrets, too.
var private = set("proxycommand localcommand remotecommand knownhostscommand setenv")

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

// StatusOf returns the status of a lower-case keyword.
func StatusOf(keyword string) Status {
	switch {
	case evaluated[keyword]:
		return Evaluated
	case known[keyword]:
		return Shown
	}
	return Unknown
}

// IsMulti reports whether all values of a keyword are used, not only the first one.
func IsMulti(keyword string) bool { return multi[keyword] }

// IsCommand reports whether the value of a keyword is a command line.
func IsCommand(keyword string) bool { return commands[keyword] }

// IsPrivate reports whether the value of a keyword must stay out of reports.
func IsPrivate(keyword string) bool { return private[keyword] }
