package operator

import (
	_ "embed"
	"html/template"
	"io"
	"log"
	"net/http"
)

//go:embed passkey.js
var script string

const registerPage = `<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<title>Register a passkey</title>
<h1>Register a passkey</h1>
<p>With a passkey, you log in to the operator pages with your fingerprint, your face or the screen lock of your device.</p>
<p><button id="register">Register a passkey</button></p>
<p id="message" role="alert"></p>
<script src="/passkey.js"></script>
`

const loginPage = `<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<title>Log in</title>
<h1>Log in</h1>
<p><button id="log-in">Log in with a passkey</button></p>
<p id="message" role="alert"></p>
<script src="/passkey.js"></script>
`

var homeTemplate = template.Must(template.New("home").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<title>Operator pages</title>
<h1>Operator pages</h1>
<ul>
<li><a href="/visitors">Visitors</a></li>
<li><a href="/live">Live view</a></li>
<li><a href="/popups">Popups</a></li>
<li><a href="/user-properties">Import user properties</a></li>
</ul>
<form method="post" action="/logout">
<p>Logged in as {{.}}. <a href="/register">Add a passkey</a> <button>Log out</button></p>
</form>
`))

func showRegister(w http.ResponseWriter, r *http.Request) {
	writePage(w, http.StatusOK, registerPage)
}

// showLogin returns the login page in place of the page that the browser requested.
func showLogin(w http.ResponseWriter) {
	writePage(w, http.StatusForbidden, loginPage)
}

func showHome(w http.ResponseWriter, r *http.Request, o operator) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := homeTemplate.Execute(w, o.Name); err != nil {
		log.Printf("operator: rendering the home page: %v", err)
	}
}

func serveScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	// Writing fails only when the browser closed the connection.
	_, _ = io.WriteString(w, script)
}

func writePage(w http.ResponseWriter, status int, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	// Writing fails only when the browser closed the connection.
	_, _ = io.WriteString(w, page)
}
