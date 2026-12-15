// sfiq-export pulls everything it can read from a Shop Floor IQ tenant into
// JSON files, driven by the tenant's own Swagger spec. It is read-only: apart
// from the login POST it only issues GET requests.
//
// Auth: either SFIQ_USER/SFIQ_PASS (POST /Account/APILogin, cookie session) or
// SFIQ_COOKIE copied from a logged-in browser session.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type swagger struct {
	Paths map[string]map[string]struct {
		Parameters []struct {
			Name     string `json:"name"`
			In       string `json:"in"`
			Required bool   `json:"required"`
		} `json:"parameters"`
	} `json:"paths"`
}

var pathParam = regexp.MustCompile(`\{([^}]+)\}`)

func main() {
	out := flag.String("out", "./export", "output directory")
	since := flag.String("since", "2018-01-01", "history start date (YYYY-MM-DD)")
	flag.Parse()

	base := strings.TrimRight(env("SFIQ_BASE", "https://busse.shopflooriq.com"), "/")
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 2 * time.Minute}
	if ck := os.Getenv("SFIQ_COOKIE"); ck != "" {
		u, _ := url.Parse(base)
		for _, part := range strings.Split(ck, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 {
				jar.SetCookies(u, []*http.Cookie{{Name: kv[0], Value: kv[1]}})
			}
		}
	} else {
		user, pass := os.Getenv("SFIQ_USER"), os.Getenv("SFIQ_PASS")
		if user == "" || pass == "" {
			log.Fatal("set SFIQ_USER and SFIQ_PASS, or SFIQ_COOKIE")
		}
		resp, err := c.PostForm(base+"/Account/APILogin", url.Values{"username": {user}, "password": {pass}})
		if err != nil {
			log.Fatalf("login: %v", err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			log.Fatalf("login failed: HTTP %d", resp.StatusCode)
		}
	}
	must(os.MkdirAll(*out, 0o755))

	raw, err := get(c, base+"/swagger/v1/swagger.json")
	if err != nil {
		log.Fatalf("swagger: %v", err)
	}
	must(os.WriteFile(filepath.Join(*out, "swagger.json"), raw, 0o644))
	var sw swagger
	must(json.Unmarshal(raw, &sw))

	// Pass 1: collections (GET paths with no path params). Remember ids.
	ids := map[string][]string{} // resource name -> ids
	paths := make([]string, 0, len(sw.Paths))
	for p := range sw.Paths {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	until := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	dated := func(params []string) url.Values {
		q := url.Values{}
		for _, n := range params {
			switch strings.ToLower(n) {
			case "startdate", "start", "from":
				q.Set(n, *since)
			case "enddate", "end", "to":
				q.Set(n, until)
			}
		}
		return q
	}
	for _, p := range paths {
		op, ok := sw.Paths[p]["get"]
		if !ok || pathParam.MatchString(p) {
			continue
		}
		var qp []string
		skip := false
		for _, prm := range op.Parameters {
			if prm.In == "query" {
				qp = append(qp, prm.Name)
				if prm.Required && len(dated([]string{prm.Name})) == 0 {
					skip = true
				}
			}
		}
		if skip {
			log.Printf("skip %s (needs params)", p)
			continue
		}
		u := base + p
		if q := dated(qp); len(q) > 0 {
			u += "?" + q.Encode()
		}
		body, err := get(c, u)
		if err != nil {
			log.Printf("GET %s: %v", p, err)
			continue
		}
		save(*out, p, body)
		var arr []map[string]any
		if json.Unmarshal(body, &arr) == nil {
			res := resourceOf(p)
			for _, it := range arr {
				if id, ok := it["Id"]; ok {
					ids[res] = append(ids[res], fmt.Sprint(id))
				}
			}
		}
	}

	// Pass 2: per-item GETs with exactly one path param (e.g. /api/Andon/{andonId}/History).
	for _, p := range paths {
		op, ok := sw.Paths[p]["get"]
		if !ok {
			continue
		}
		m := pathParam.FindAllStringSubmatch(p, -1)
		if len(m) != 1 {
			continue
		}
		list := ids[resourceOf(p)]
		if len(list) == 0 {
			continue
		}
		var qp []string
		for _, prm := range op.Parameters {
			if prm.In == "query" {
				qp = append(qp, prm.Name)
			}
		}
		q := dated(qp)
		for _, id := range list {
			u := base + strings.Replace(p, m[0][0], url.PathEscape(id), 1)
			if len(q) > 0 {
				u += "?" + q.Encode()
			}
			body, err := get(c, u)
			if err != nil {
				log.Printf("GET %s: %v", u, err)
				continue
			}
			save(*out, strings.Replace(p, m[0][0], id, 1), body)
		}
	}
	log.Printf("done -> %s", *out)
}

func resourceOf(p string) string {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) >= 2 && parts[0] == "api" {
		return parts[1]
	}
	return parts[0]
}

func save(dir, p string, body []byte) {
	name := strings.NewReplacer("/", "_", "{", "", "}", "").Replace(strings.Trim(p, "/")) + ".json"
	must(os.WriteFile(filepath.Join(dir, name), body, 0o644))
	log.Printf("saved %s (%d bytes)", name, len(body))
}

func get(c *http.Client, u string) ([]byte, error) {
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return b, err
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
