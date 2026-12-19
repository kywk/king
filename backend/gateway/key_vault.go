package gateway

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"regexp"
	"slices"
	"strings"

	"github.com/go-jose/go-jose/v4"
)

var (
	vaultProbe  = regexp.MustCompile("^/king-demo/vault/[a-z][a-z0-9-]{0,62}$")
	keyFields   = writeSchema{"kid": writeIdentifier, "name": writeNullable(writeIdentifier), "set": writeNullable(writeRelation), "pem": validPEM, "jwk": writeString, "tags": writeNullable(tlsTags)}
	setFields   = writeSchema{"name": writeIdentifier, "tags": writeNullable(tlsTags)}
	vaultFields = writeSchema{"name": writeEnum("env"), "prefix": func(v any) bool {
		s, _ := v.(string)
		return readSlug.MatchString(s) && len(s) > 1 && !strings.HasSuffix(s, "-") && s != "env"
	}, "config": sampleConfig, "tags": writeNullable(tlsTags)}
)

func secretKind(kind string) bool { return kind == "keys" || kind == "key-sets" || kind == "vaults" }

func sampleConfig(v any) bool {
	cfg, ok := v.(writeObject)
	return ok && len(cfg) == 1 && cfg["prefix"] == "KING_T17_"
}

func approvedPublic(v any) bool {
	switch k := v.(type) {
	case *rsa.PublicKey:
		return k.N.BitLen() >= 2048 && k.N.BitLen() <= 8192 && k.E == 65537
	case *ecdsa.PublicKey:
		return k.Curve.Params().BitSize == 256 && k.Curve.IsOnCurve(k.X, k.Y)
	}
	return false
}

func validJWK(v, kid any) bool {
	s, _ := v.(string)
	obj, ok := writeDecode([]byte(s))
	if !ok || obj["kid"] != kid || !writeEnum("RSA", "EC")(obj["kty"]) {
		return false
	}
	allowed := strings.Fields("kid kty use alg crv x y d")
	if obj["kty"] == "RSA" {
		allowed = strings.Fields("kid kty use alg n e")
		if obj["d"] != nil {
			if obj["p"] == nil || obj["q"] == nil {
				return false
			}
			allowed = append(allowed, "d", "p", "q", "dp", "dq", "qi")
		}
	}
	for k, v := range obj {
		if !slices.Contains(allowed, k) || !writeString(v) || v == "" {
			return false
		}
	}
	var key jose.JSONWebKey
	if json.Unmarshal([]byte(s), &key) != nil || !key.Valid() || !approvedPublic(key.Public().Key) {
		return false
	}
	switch k := key.Key.(type) {
	case *rsa.PrivateKey:
		return k.Validate() == nil
	case *ecdsa.PrivateKey:
		x, y := k.Curve.ScalarBaseMult(k.D.Bytes())
		return k.D.Sign() > 0 && k.D.Cmp(k.Params().N) < 0 && x.Cmp(k.X) == 0 && y.Cmp(k.Y) == 0
	}
	return true
}

func keyBlock(v any) *pem.Block {
	s, _ := v.(string)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	b, rest := pem.Decode([]byte(s))
	if b == nil || len(b.Headers) > 0 || len(bytes.TrimSpace(rest)) != 0 || strings.TrimSpace(s) != strings.TrimSpace(string(pem.EncodeToMemory(b))) {
		return nil
	}
	return b
}

func validPEM(v any) bool {
	pair, ok := v.(writeObject)
	if !ok || len(pair) != 2 {
		return false
	}
	pub, priv := keyBlock(pair["public_key"]), keyBlock(pair["private_key"])
	if pub == nil || pub.Type != "PUBLIC KEY" || priv == nil {
		return false
	}
	var key any
	var err error
	switch priv.Type {
	case "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(priv.Bytes)
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(priv.Bytes)
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(priv.Bytes)
	default:
		return false
	}
	signer, ok := key.(crypto.Signer)
	if err != nil || !ok || !approvedPublic(signer.Public()) {
		return false
	}
	der, err := x509.MarshalPKIXPublicKey(signer.Public())
	return err == nil && bytes.Equal(pub.Bytes, der)
}

func (op writeOperation) validSecret(before writeObject) bool {
	create := op.method == "POST"
	switch op.kind {
	case "key-sets":
		return !create || op.body["name"] != nil
	case "vaults":
		if create {
			return op.body["name"] == "env" && op.body["prefix"] != nil && sampleConfig(op.body["config"])
		}
		cfg, _ := before["config"].(writeObject)
		return before["name"] == "env" && cfg["prefix"] == "KING_T17_" && vaultFields["prefix"](before["prefix"]) && op.body["name"] == nil && op.body["prefix"] == nil && op.body["config"] == nil
	}
	if op.method == "DELETE" {
		return true
	}
	kid := op.body["kid"]
	if kid == nil {
		kid = before["kid"]
	}
	if !writeIdentifier(kid) {
		return false
	}
	if op.body["jwk"] != nil {
		return op.body["pem"] == nil && before["pem"] == nil && validJWK(op.body["jwk"], kid)
	}
	if op.body["pem"] != nil {
		return before["jwk"] == nil
	}
	return !create && (before["jwk"] == nil || kid == before["kid"])
}

func secretProject(kind string, obj writeObject) writeObject {
	out := writeObject{}
	if writeIdentifier(obj["id"]) {
		out["id"] = obj["id"]
	}
	for k, check := range writeFields[kind] {
		if k != "pem" && k != "jwk" && k != "config" && obj[k] != nil && check(obj[k]) {
			out[k] = obj[k]
		}
	}
	if kind == "keys" {
		if obj["jwk"] != nil {
			out["format"] = "JWK"
			s, _ := obj["jwk"].(string)
			j, _ := writeDecode([]byte(s))
			out["private_present"] = j["d"] != nil || j["k"] != nil
		}
		if pair, ok := obj["pem"].(writeObject); ok {
			out["format"] = "PEM"
			out["private_present"] = pair["private_key"] != nil
		}
	}
	if kind == "vaults" {
		cfg, _ := obj["config"].(writeObject)
		out["sample"] = out["name"] == "env" && out["prefix"] != nil && cfg["prefix"] == "KING_T17_"
	}
	return out
}

// Only key material is exempt from the Admin API's PEM check.
func safeKeyResponse(obj writeObject, c connector) bool {
	for k, v := range obj {
		if k == "jwk" || k == "pem" {
			continue
		}
		if k == "data" {
			rows, ok := v.([]any)
			if !ok {
				return false
			}
			for _, item := range rows {
				row, ok := item.(writeObject)
				if !ok || !safeKeyResponse(row, c) {
					return false
				}
			}
		} else if !readSafe(k, c.secret, c.origin) || !readSafe(v, c.secret, c.origin) {
			return false
		}
	}
	return true
}

func matchesReference(v any, match func(string) bool) bool {
	switch x := v.(type) {
	case string:
		return match(x)
	case []any:
		for _, item := range x {
			if matchesReference(item, match) {
				return true
			}
		}
	case writeObject:
		for _, item := range x {
			if matchesReference(item, match) {
				return true
			}
		}
	}
	return false
}

func (op writeOperation) resolveSecret(ctx context.Context, c connector, p *writePlan) error {
	if op.kind == "keys" && op.method != "DELETE" {
		set := writeRef(op.body, "set")
		if _, provided := op.body["set"]; !provided {
			set = writeRef(p.before, "set")
		}
		if set != "" {
			res, err := c.lookup(ctx, "key-sets", set, false)
			if err != nil {
				return err
			}
			if res.data["id"] != set {
				return writeInvalid
			}
			p.scope["set"] = res.data
		}
		kid := op.body["kid"]
		if kid == nil {
			kid = p.before["kid"]
		}
		return c.visitTLSReferences(ctx, "keys", func(row writeObject) error {
			if row["id"] != p.id && row["kid"] == kid && writeRef(row, "set") == set {
				return writeInvalid
			}
			return nil
		})
	}
	if op.method != "DELETE" {
		return nil
	}
	kinds := []string{"plugins"}
	if op.kind == "key-sets" {
		kinds = append(kinds, "keys")
	}
	if op.kind == "vaults" {
		kinds = append(kinds, "keys", "services", "routes", "upstreams")
	}
	refs := []string{}
	for _, kind := range kinds {
		err := c.visitTLSReferences(ctx, kind, func(row writeObject) error {
			match := false
			switch op.kind {
			case "key-sets":
				if kind == "keys" && row["set"] != nil && !writeRelation(row["set"]) {
					return writeUpstream
				}
				match = writeRef(row, "set") == p.id || secretReference(row["config"], p.id, p.before["name"])
			case "keys":
				match = secretReference(row["config"], p.id, p.before["name"], p.before["kid"])
			case "vaults":
				prefix := "{vault://" + p.before["prefix"].(string) + "/"
				match = matchesReference(row, func(s string) bool { return strings.Contains(s, prefix) })
			}
			if match {
				refs = append(refs, kind+"/"+row["id"].(string))
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	slices.Sort(refs)
	p.scope["references"] = refs
	p.scope["blocked"] = len(refs) > 0
	return nil
}

func secretReference(v any, ids ...any) bool {
	return matchesReference(v, func(s string) bool { return s != "" && slices.Contains(ids, any(s)) })
}
