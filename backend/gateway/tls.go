package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"net/url"
	"slices"
	"strings"
	"time"
)

func tlsKind(kind string) bool {
	return kind == "certificates" || kind == "ca_certificates" || kind == "snis"
}

func tlsTags(v any) bool {
	if !writeStrings(v) {
		return false
	}
	for _, tag := range v.([]any) {
		if !writeIdentifier(tag) {
			return false
		}
	}
	return true
}

var (
	tlsCertificateFields = writeSchema{"cert": writeString, "key": writeString, "tags": writeNullable(tlsTags)}
	tlsCAFields          = writeSchema{"cert": writeString, "tags": writeNullable(tlsTags)}
	tlsSNIFields         = writeSchema{"name": writeIdentifier, "certificate": writeRelation, "tags": writeNullable(tlsTags)}
)

// Parse the entire bundle so trailing key material cannot enter the certificate field.
func tlsLeaf(v any) *x509.Certificate {
	s, _ := v.(string)
	rest := bytes.TrimSpace([]byte(s))
	var leaf *x509.Certificate
	for len(rest) > 0 {
		if !bytes.HasPrefix(rest, []byte("-----BEGIN CERTIFICATE-----")) {
			return nil
		}
		block, tail := pem.Decode(rest)
		if block == nil || block.Type != "CERTIFICATE" {
			return nil
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil
		}
		if leaf == nil {
			leaf = cert
		}
		rest = bytes.TrimSpace(tail)
	}
	return leaf
}

func tlsMetadata(v any) writeObject {
	cert := tlsLeaf(v)
	if cert == nil {
		return writeObject{"invalid": true}
	}
	sum := sha256.Sum256(cert.Raw)
	return writeObject{"sha256": hex.EncodeToString(sum[:]), "not_before": cert.NotBefore.UTC(), "not_after": cert.NotAfter.UTC(), "dns_names": cert.DNSNames}
}

func tlsProject(kind string, obj writeObject) writeObject {
	out := writeObject{}
	if writeIdentifier(obj["id"]) {
		out["id"] = obj["id"]
	}
	if tlsTags(obj["tags"]) {
		out["tags"] = obj["tags"]
	}
	if kind == "snis" {
		if writeIdentifier(obj["name"]) {
			out["name"] = obj["name"]
		}
		if id := writeRef(obj, "certificate"); writeIdentifier(id) {
			out["certificate"] = writeObject{"id": id}
		}
	} else {
		out["certificate_info"] = tlsMetadata(obj["cert"])
	}
	return out
}

// Only internal certificate lookups and submissions may contain PEM. The raw
// response stays local for proof binding and is projected before returning.
func safeAdminResponse(path string, obj writeObject, c connector) bool {
	if path == "/keys" || strings.HasPrefix(path, "/keys/") || strings.HasPrefix(path, "/keys?") {
		return safeKeyResponse(obj, c)
	}
	if strings.HasPrefix(path, "/certificates/") || path == "/certificates" || strings.HasPrefix(path, "/ca_certificates/") || path == "/ca_certificates" {
		safe := writeObject{}
		for k, v := range obj {
			switch k {
			case "cert", "key", "cert_alt", "key_alt":
				continue
			}
			safe[k] = v
		}
		return readSafe(safe, c.secret, c.origin)
	}
	return readSafe(obj, c.secret, c.origin)
}

func validNow(cert *x509.Certificate) bool {
	now := time.Now()
	return cert != nil && !now.Before(cert.NotBefore) && now.Before(cert.NotAfter)
}

func (op writeOperation) validTLS() bool {
	if op.kind == "snis" {
		return op.method != "POST" || op.body["name"] != nil && op.body["certificate"] != nil
	}
	if op.body["cert"] == nil {
		return op.method != "POST" && op.body["key"] == nil
	}
	leaf := tlsLeaf(op.body["cert"])
	if !validNow(leaf) {
		return false
	}
	if op.kind == "ca_certificates" {
		return leaf.IsCA
	}
	key, _ := op.body["key"].(string)
	block, tail := pem.Decode([]byte(key))
	if block == nil || len(bytes.TrimSpace(tail)) != 0 || !strings.HasPrefix(strings.TrimSpace(key), "-----BEGIN "+block.Type+"-----") {
		return false
	}
	_, err := tls.X509KeyPair([]byte(op.body["cert"].(string)), []byte(key))
	return err == nil
}

func (op writeOperation) resolveTLS(ctx context.Context, c connector, p *writePlan) error {
	if op.kind == "snis" {
		if op.method == "DELETE" {
			return nil
		}
		name, _ := op.body["name"].(string)
		if name == "" {
			name, _ = p.before["name"].(string)
		}
		if !writeIdentifier(name) {
			return writeInvalid
		}
		if name != p.before["name"] {
			if _, err := c.lookup(ctx, "snis", name, true); err != nil {
				return err
			}
		}
		id := writeRef(op.body, "certificate")
		if id == "" {
			id = writeRef(p.before, "certificate")
		}
		if !writeIdentifier(id) {
			return writeInvalid
		}
		res, err := c.lookup(ctx, "certificates", id, false)
		if err != nil {
			return err
		}
		leaf := tlsLeaf(res.data["cert"])
		if res.data["id"] != id || !validNow(leaf) || leaf.VerifyHostname(name) != nil {
			return writeInvalid
		}
		p.scope["certificate"] = tlsMetadata(res.data["cert"])
		return nil
	}
	if op.method == "POST" {
		return nil
	}
	if c.enterprise && op.kind == "ca_certificates" {
		return c.globalCAReferences(ctx, p)
	}
	kinds := []string{"services"}
	if op.kind == "certificates" {
		kinds = append(kinds, "upstreams", "snis")
	}
	refs := []string{}
	leaf := tlsLeaf(op.body["cert"])
	for _, kind := range kinds {
		err := c.visitTLSReferences(ctx, kind, func(row writeObject) error {
			match := writeRef(row, "client_certificate") == p.id
			if op.kind == "ca_certificates" {
				match = false
				if row["ca_certificates"] != nil && !writeStrings(row["ca_certificates"]) {
					return writeUpstream
				}
				ids, _ := row["ca_certificates"].([]any)
				match = slices.Contains(ids, any(p.id))
			} else if kind == "snis" {
				if !writeIdentifier(writeRef(row, "certificate")) || !writeIdentifier(row["name"]) {
					return writeUpstream
				}
				match = writeRef(row, "certificate") == p.id
				if match && leaf != nil && leaf.VerifyHostname(row["name"].(string)) != nil {
					return writeInvalid
				}
			} else if row["client_certificate"] != nil && !writeIdentifier(writeRef(row, "client_certificate")) {
				return writeUpstream
			}
			if match {
				ref := kind + "/" + row["id"].(string)
				if writeIdentifier(row["name"]) {
					ref += " " + row["name"].(string)
				}
				refs = append(refs, ref)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	slices.Sort(refs)
	p.scope["references"] = refs
	p.scope["blocked"] = op.method == "DELETE" && len(refs) > 0
	return nil
}

// Rebuild each URL from a validated cursor. Never follow an upstream next URL.
func (c connector) visitTLSReferences(ctx context.Context, kind string, visit func(writeObject) error) error {
	path := "/" + kind + "?size=100"
	seen := map[string]bool{}
	for {
		res, err := c.call(ctx, "GET", path, nil, "")
		if err != nil {
			return err
		}
		rows, ok := res.data["data"].([]any)
		if res.status != 200 || !ok {
			return writeUpstream
		}
		for _, v := range rows {
			row, ok := v.(writeObject)
			if !ok || !writeIdentifier(row["id"]) {
				return writeUpstream
			}
			if err := visit(row); err != nil {
				return err
			}
		}
		if res.data["next"] == nil && res.data["offset"] == nil {
			return nil
		}
		cursor, _ := res.data["offset"].(string)
		if !validReadOffset(cursor) || seen[cursor] {
			return writeUpstream
		}
		seen[cursor] = true
		path = "/" + kind + "?size=100&offset=" + url.QueryEscape(cursor)
	}
}

// Bind submitted references to the certificate fingerprints in the preview proof.
func (op writeOperation) resolveClientTLS(ctx context.Context, c connector, p *writePlan) error {
	check := func(kind, id string) error {
		if !writeIdentifier(id) {
			return writeInvalid
		}
		lookup := c
		if kind == "ca_certificates" && c.globalCA {
			lookup.workspace = ""
		}
		res, err := lookup.lookup(ctx, kind, id, false)
		if err != nil {
			return err
		}
		leaf := tlsLeaf(res.data["cert"])
		if res.data["id"] != id || !validNow(leaf) || kind == "ca_certificates" && !leaf.IsCA {
			return writeInvalid
		}
		p.scope[kind+"/"+id] = tlsMetadata(res.data["cert"])
		return nil
	}
	if id := writeRef(op.body, "client_certificate"); id != "" {
		if err := check("certificates", id); err != nil {
			return err
		}
	}
	ids, _ := op.body["ca_certificates"].([]any)
	for _, v := range ids {
		if err := check("ca_certificates", v.(string)); err != nil {
			return err
		}
	}
	return nil
}
