package main

import (
	"net/url"
	"strconv"
)

// The window's bootstrap script runs on subsequent navigations too. Identify
// only the actual top-level desktop page. Never put its key into the script.
func (p windowPage) desktopURL() string {
	u, err := url.Parse(p.address)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Hostname() != "127.0.0.1" ||
		u.EscapedPath() != "/" || u.RawQuery != "" || u.ForceQuery {
		return ""
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return ""
	}
	return "http://" + u.Host + "/"
}

func (p windowPage) desktopScript(script string) string {
	page := p.desktopURL()
	if page == "" {
		return ""
	}
	return "if (window === window.top && location.href.split('#')[0] === " + strconv.Quote(page) + ") {\n" + script + "\n}"
}
