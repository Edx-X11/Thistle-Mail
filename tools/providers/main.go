// Writes wiki/Providers.md from the app's own list, so the two always agree:  go run ./tools/providers > wiki/Providers.md
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/Edx-X11/Thistle-Mail/internal/engine"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "json" { // for the website
		type one struct {
			ID      string   `json:"id"`
			Name    string   `json:"name"`
			Domains []string `json:"domains"`
			Sign    string   `json:"sign"`
			Browser string   `json:"browser,omitempty"`
			Help    string   `json:"help"`
			Link    string   `json:"link,omitempty"`
			Desk    bool     `json:"desk,omitempty"`
		}
		l := []one{}
		for _, p := range engine.Providers {
			l = append(l, one{p.ID, p.Name, append([]string{}, p.Domains...), p.Sign, p.Browser, p.Help, p.Link, p.Desk})
		}
		json.NewEncoder(os.Stdout).Encode(l)
		return
	}
	fmt.Print("# Providers\n\nType your address and Thistle Mail finds the servers. These are the ones it knows by itself, and every server here is checked once a week.\n\nWhen it doesn't know an address, it looks up who runs mail for that domain, then the domain's own published settings.\n\n## Read and send right here\n\n| Provider | Addresses | You sign in with | Good to know |\n|---|---|---|---|\n")
	sign := map[string]string{"app": "An app password", "password": "Your password", "microsoft": "A code on Microsoft's page"}
	var web []engine.Provider
	for _, p := range engine.Providers {
		if p.Sign == "web" {
			web = append(web, p)
			continue
		}
		if p.ID == "other" {
			continue
		}
		d := p.Domains
		if len(d) > 6 {
			d = append(append([]string{}, d[:6]...), "and more")
		}
		where := strings.Join(d, ", ")
		if where == "" {
			where = "Your own domain"
		}
		if p.ID == "outlook" {
			p.Help += " [Setting it up](Signing-In)"
		}
		if p.Browser == "google" {
			p.Help += " Or [sign in on Google's page](Signing-In)."
		}
		fmt.Printf("| %s | %s | %s | %s |\n", p.Name, where, sign[p.Sign], p.Help)
	}
	fmt.Print("\nThe same goes for addresses these services took over: Hotmail, MSN and Live are Outlook; Rocketmail and Ymail are Yahoo; Verizon, CompuServe and Netscape are AOL; Prodigy and SBCGlobal are AT&T; iName is Mail.com. Google Workspace and Microsoft 365 work as Gmail and Outlook do.\n\n## A shortcut to their own site\n\nThese don't let other apps in, or not in a way we could check. Thistle Mail keeps them in your list and opens their site.\n\n")
	for _, p := range web {
		fmt.Printf("- **%s.** %s\n", p.Name, p.Help)
	}
	fmt.Print(`
## Your own server

Any server with IMAP and SMTP over TLS works: Dovecot with Postfix, Exim, OpenSMTPD or Haraka, Stalwart, Zimbra, Mailcow, Mail-in-a-Box, iRedMail and others. Roundcube and Nextcloud Mail are pages in front of such a server, so use the same server names here. Choose **Your own server, or another** and type them in.

- **MXroute** gives every customer a different server. Its welcome email says which.
- **Amazon WorkMail** uses imap.mail.REGION.awsapps.com and smtp.mail.REGION.awsapps.com. AWS ends it on 31 March 2027.
- **ImprovMX** only forwards mail, so there's no mailbox to read.

## Closed

**Skiff** closed in August 2024 and **CTemplar** in May 2022. The app says so if you type one of their addresses.
`)
}
