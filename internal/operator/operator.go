// Package operator provides the operator pages only to operators, the marketers and engineers who log in with passkeys.
package operator

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ParseOrigin parses the origin at which operators open the operator pages, such as https://admin.example.com.
func ParseOrigin(origin string) (*url.URL, error) {
	u, err := url.Parse(origin)
	if err != nil {
		return nil, err
	}
	if u.Host == "" || u.Scheme+"://"+u.Host != origin {
		return nil, fmt.Errorf("%q is not a scheme and a host such as https://admin.example.com", origin)
	}
	if net.ParseIP(u.Hostname()) != nil {
		return nil, errors.New("passkeys need a host name, not an IP address")
	}
	// Browsers provide passkeys over plain HTTP only on localhost.
	if u.Scheme != "https" && (u.Scheme != "http" || u.Hostname() != "localhost") {
		return nil, errors.New("the scheme must be https, except for http://localhost")
	}
	// Browsers send the host in lower case and without the default port, so another form would match no request.
	defaultPort := map[string]string{"https": ":443", "http": ":80"}[u.Scheme]
	if host := strings.TrimSuffix(strings.ToLower(u.Host), defaultPort); u.Host != host {
		return nil, fmt.Errorf("browsers send this origin as %s://%s, so set it in that form", u.Scheme, host)
	}
	return u, nil
}
